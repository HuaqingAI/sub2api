package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	quotaForecastBuyMetric    = "openai_quota_buy_count"
	quotaForecastUrgentMetric = "openai_quota_urgent"
	quotaForecastDataMetric   = "openai_quota_data_issue"
)

func isQuotaForecastMetric(metric string) bool {
	return metric == quotaForecastBuyMetric || metric == quotaForecastUrgentMetric || metric == quotaForecastDataMetric
}

func requiredOpsAlertBreaches(rule *OpsAlertRule, interval time.Duration) int {
	if isQuotaForecastMetric(rule.MetricType) {
		// Forecast metrics already confirm separate 15-minute batches. A skipped
		// batch must not let the generic sustained timer resolve an active alert.
		return 1
	}
	return requiredSustainedBreaches(rule.SustainedMinutes, interval)
}

func (s *OpsService) validateQuotaForecastRule(ctx context.Context, rule *OpsAlertRule) error {
	if !isQuotaForecastMetric(rule.MetricType) || !rule.Enabled {
		return nil
	}
	settings, err := s.GetOpenAIQuotaForecastSettings(ctx)
	if err != nil {
		return err
	}
	platform, groupID, _ := parseOpsAlertRuleScope(rule.Filters)
	scope, _ := rule.Filters["scope_id"].(string)
	if platform != PlatformOpenAI || scope == "" || scope != settings.ScopeID || !quotaForecastSameGroup(groupID, settings.GroupID) {
		return infraerrors.BadRequest("QUOTA_FORECAST_RULE_SCOPE", "Bind the rule to the current OpenAI quota forecast scope")
	}
	if rule.WindowMinutes != 1 || rule.SustainedMinutes != 1 {
		return infraerrors.BadRequest("QUOTA_FORECAST_RULE_WINDOW", "Quota forecast rules use a one-minute evaluation window and duration")
	}
	return nil
}

func quotaForecastSameGroup(a, b *int64) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

type quotaForecastAlertCacheKey struct{}

// This cache belongs to one evaluation round, so it cannot leak across policies.
type quotaForecastAlertCache struct {
	loaded   bool
	settings *QuotaForecastSettings
	runs     []QuotaForecastRun
	err      error
}

func withQuotaForecastAlertCache(ctx context.Context) context.Context {
	return context.WithValue(ctx, quotaForecastAlertCacheKey{}, &quotaForecastAlertCache{})
}

func (s *OpsService) quotaForecastAlertData(ctx context.Context) (*QuotaForecastSettings, []QuotaForecastRun, error) {
	cache, _ := ctx.Value(quotaForecastAlertCacheKey{}).(*quotaForecastAlertCache)
	if cache == nil {
		cache = &quotaForecastAlertCache{}
	}
	if !cache.loaded {
		cache.loaded = true
		forecast, err := s.quotaForecastService(ctx)
		if err != nil {
			cache.err = err
		} else {
			cache.settings, cache.runs, cache.err = forecast.RecentRuns(ctx, 4)
		}
	}
	return cache.settings, cache.runs, cache.err
}

func (s *OpsService) quotaForecastRuleMetric(ctx context.Context, rule *OpsAlertRule, now time.Time) (float64, bool, string) {
	settings, runs, err := s.quotaForecastAlertData(ctx)
	if err != nil || settings == nil || settings.Mode != "live" {
		return 0, false, ""
	}
	platform, groupID, _ := parseOpsAlertRuleScope(rule.Filters)
	scope, _ := rule.Filters["scope_id"].(string)
	if platform != PlatformOpenAI || scope != settings.ScopeID || scope == "" || !quotaForecastSameGroup(groupID, settings.GroupID) {
		return 0, false, ""
	}
	return quotaForecastMetricValue(rule.MetricType, *settings, runs, now)
}

func quotaForecastMetricValue(metric string, settings QuotaForecastSettings, runs []QuotaForecastRun, now time.Time) (float64, bool, string) {
	var current *QuotaForecastReport
	if len(runs) > 0 {
		current = runs[0].Report
	}
	fresh := current != nil && current.ScopeID == settings.ScopeID && current.PolicyID == settings.PolicyID &&
		!current.AsOf.After(now) && now.Before(current.ValidUntil) && current.State != "stale"
	if metric == quotaForecastDataMetric {
		if !fresh {
			if !settings.UpdatedAt.IsZero() && now.Sub(settings.UpdatedAt) >= 45*time.Minute {
				return 1, true, "OpenAI quota forecast has no current result. Check the task heartbeat and local quota observations."
			}
			return 0, false, ""
		}
		if current.State == "empty" {
			return 1, true, "OpenAI quota forecast scope contains no matching accounts. Check the selected group and plan."
		}
		if current.State == "ready" {
			return 0, true, "OpenAI quota forecast observations are available."
		}
		if !settings.UpdatedAt.IsZero() && now.Sub(settings.UpdatedAt) >= 24*time.Hour && len(runs) >= 4 {
			for i := 0; i < 4; i++ {
				if runs[i].Report == nil || runs[i].Report.State == "ready" || !quotaForecastRunMatches(runs[i], settings) ||
					runs[i].Report.AsOf.Before(settings.UpdatedAt.Add(24*time.Hour)) ||
					(i > 0 && runs[i-1].BucketAt.Sub(runs[i].BucketAt) != 15*time.Minute) {
					return 0, false, ""
				}
			}
			return 1, true, "OpenAI quota forecast observations remain insufficient after the initial 24-hour collection period."
		}
		return 0, false, ""
	}
	if !fresh {
		return 0, false, ""
	}
	description := quotaForecastDescription(current)
	if metric == quotaForecastUrgentMetric && quotaForecastUrgent(current, now) {
		return 1, true, description
	}
	if len(runs) < 2 || !quotaForecastRunMatches(runs[0], settings) || !quotaForecastRunMatches(runs[1], settings) ||
		runs[0].BucketAt.Sub(runs[1].BucketAt) != 15*time.Minute {
		return 0, false, ""
	}
	previous := runs[1].Report
	if current.State != "ready" || previous == nil || previous.State != "ready" || previous.AsOf.After(now) || !now.Before(previous.ValidUntil) ||
		previous.ScopeID != settings.ScopeID || previous.PolicyID != settings.PolicyID ||
		(previous.Decision.OrderBy != nil && !previous.Decision.OrderBy.Before(previous.AsOf) && !now.Before(*previous.Decision.OrderBy)) ||
		current.Decision.RecommendedAccounts == nil || previous.Decision.RecommendedAccounts == nil {
		return 0, false, ""
	}
	if metric == quotaForecastUrgentMetric {
		if (current.ShortRisk && previous.ShortRisk) || (current.BlockedRisk && previous.BlockedRisk) {
			return 1, true, description
		}
		if !quotaForecastUrgent(previous, now) && !current.ShortRisk && !current.BlockedRisk && !previous.ShortRisk && !previous.BlockedRisk {
			return 0, true, description
		}
		return 0, false, ""
	}
	if metric == quotaForecastBuyMetric {
		value, old := *current.Decision.RecommendedAccounts, *previous.Decision.RecommendedAccounts
		if (value > 0) != (old > 0) || (current.Decision.OrderBy != nil && !now.Before(*current.Decision.OrderBy) && current.AsOf.Before(*current.Decision.OrderBy)) {
			return 0, false, ""
		}
		return float64(value), true, description
	}
	return 0, false, ""
}

func quotaForecastRunMatches(run QuotaForecastRun, settings QuotaForecastSettings) bool {
	return run.ScopeID == settings.ScopeID && run.PolicyID == settings.PolicyID && run.ModelVersion == 1
}

func quotaForecastUrgent(report *QuotaForecastReport, now time.Time) bool {
	if report == nil {
		return false
	}
	if report.Supply.NoSupply && report.Scope.AccountCount > 0 && report.Quality.UnknownCount == 0 {
		return true
	}
	if report.State != "ready" {
		return false
	}
	return report.Decision.PreArrivalGapPP > 0.000001 || (report.Decision.OrderBy != nil && !now.Before(*report.Decision.OrderBy))
}

func quotaForecastDescription(report *QuotaForecastReport) string {
	if report == nil {
		return "OpenAI quota forecast is unavailable."
	}
	number := "undetermined"
	if report.Decision.RecommendedAccounts != nil {
		number = fmt.Sprintf("%d", *report.Decision.RecommendedAccounts)
	}
	deadline, gap := "none", "none"
	if report.Decision.OrderBy != nil {
		deadline = report.Decision.OrderBy.UTC().Format(time.RFC3339)
	}
	if report.Buffered.FirstGapAt != nil {
		gap = report.Buffered.FirstGapAt.UTC().Format(time.RFC3339)
	}
	scope := "all groups"
	if report.Scope.GroupID != nil {
		scope = fmt.Sprintf("group #%d", *report.Scope.GroupID)
	}
	return fmt.Sprintf("OpenAI %s quota forecast, %s. Action %s. Additional accounts %s. First buffered weekly gap %s. Order by %s. Pre-arrival gap %.2f pp. Available %.2f pp, pending %.2f pp, resets in 24h %d. Confidence %s. %s", report.Scope.PlanKey, scope,
		report.Decision.Action, number, gap, deadline, report.Decision.PreArrivalGapPP, report.Supply.AvailablePP,
		report.Supply.PendingPP, report.Supply.Resets24h, report.Quality.Confidence, strings.Join(report.Decision.ReasonCodes, ", "))
}
