package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestQuotaForecastAlertRequiresIndependentBatches(t *testing.T) {
	now := time.Date(2026, 12, 25, 8, 0, 0, 0, time.UTC)
	settings := QuotaForecastSettings{ScopeID: "scope", PolicyID: "policy", Mode: "live", UpdatedAt: now.Add(-48 * time.Hour)}
	makeRun := func(at time.Time, number int) QuotaForecastRun {
		return QuotaForecastRun{ScopeID: settings.ScopeID, PolicyID: settings.PolicyID, ModelVersion: 1, BucketAt: at,
			Report: &QuotaForecastReport{State: "ready", ScopeID: settings.ScopeID, PolicyID: settings.PolicyID, AsOf: at, ValidUntil: at.Add(45 * time.Minute),
				Decision: QuotaForecastDecision{Action: "buy", RecommendedAccounts: &number}}}
	}
	current, previous := makeRun(now, 2), makeRun(now.Add(-15*time.Minute), 1)
	value, ok, _ := quotaForecastMetricValue(quotaForecastBuyMetric, settings, []QuotaForecastRun{current}, now)
	require.False(t, ok)
	require.Zero(t, value)
	value, ok, description := quotaForecastMetricValue(quotaForecastBuyMetric, settings, []QuotaForecastRun{current, previous}, now)
	require.True(t, ok)
	require.Equal(t, float64(2), value)
	require.Contains(t, description, "Additional accounts 2")
	// Repeated evaluation of one batch cannot satisfy confirmation.
	_, ok, _ = quotaForecastMetricValue(quotaForecastBuyMetric, settings, []QuotaForecastRun{current, current}, now)
	require.False(t, ok)
	current.Report.Decision.RecommendedAccounts = new(int)
	_, ok, _ = quotaForecastMetricValue(quotaForecastBuyMetric, settings, []QuotaForecastRun{current, previous}, now)
	require.False(t, ok, "one zero result cannot resolve a purchase alert")
	previous.Report.Decision.RecommendedAccounts = new(int)
	value, ok, _ = quotaForecastMetricValue(quotaForecastBuyMetric, settings, []QuotaForecastRun{current, previous}, now)
	require.True(t, ok)
	require.Zero(t, value)
}

func TestQuotaForecastAlertsDoNotResolveOnUnavailableData(t *testing.T) {
	now := time.Date(2026, 12, 25, 8, 0, 0, 0, time.UTC)
	settings := QuotaForecastSettings{ScopeID: "s", PolicyID: "p", UpdatedAt: now.Add(-time.Hour)}
	for _, metric := range []string{quotaForecastBuyMetric, quotaForecastUrgentMetric} {
		_, ok, _ := quotaForecastMetricValue(metric, settings, nil, now)
		require.False(t, ok)
	}
	value, ok, _ := quotaForecastMetricValue(quotaForecastDataMetric, settings, nil, now)
	require.True(t, ok)
	require.Equal(t, float64(1), value)
	settings.UpdatedAt = now
	_, ok, _ = quotaForecastMetricValue(quotaForecastDataMetric, settings, nil, now)
	require.False(t, ok, "allow the first collection slot")
}

func TestQuotaForecastEmergencyUsesFreshKnownSupply(t *testing.T) {
	now := time.Date(2026, 12, 25, 8, 0, 0, 0, time.UTC)
	settings := QuotaForecastSettings{ScopeID: "s", PolicyID: "p"}
	report := &QuotaForecastReport{State: "warming_up", ScopeID: "s", PolicyID: "p", AsOf: now, ValidUntil: now.Add(45 * time.Minute),
		Scope: QuotaForecastScope{AccountCount: 2}, Supply: QuotaForecastSupply{NoSupply: true}}
	runs := []QuotaForecastRun{{Report: report}}
	value, ok, _ := quotaForecastMetricValue(quotaForecastUrgentMetric, settings, runs, now)
	require.True(t, ok)
	require.Equal(t, float64(1), value)
	report.Quality.UnknownCount = 1
	_, ok, _ = quotaForecastMetricValue(quotaForecastUrgentMetric, settings, runs, now)
	require.False(t, ok)
	report.Quality.UnknownCount = 0
	_, ok, _ = quotaForecastMetricValue(quotaForecastUrgentMetric, settings, runs, now.Add(time.Hour))
	require.False(t, ok)
}

func TestQuotaForecastDescriptionHasOnlyPoolDetails(t *testing.T) {
	count := 1
	report := &QuotaForecastReport{Scope: QuotaForecastScope{PlanKey: "pro"}, Decision: QuotaForecastDecision{RecommendedAccounts: &count},
		Accounts: []QuotaForecastAccount{{AccountID: 89123456789}}}
	description := quotaForecastDescription(report)
	require.Contains(t, description, "pro")
	require.NotContains(t, description, "89123456789")
}

func TestQuotaForecastAlertDoesNotUseGenericSustainedCounter(t *testing.T) {
	for _, interval := range []time.Duration{time.Second, 15 * time.Second, time.Minute, time.Hour} {
		for _, metric := range []string{quotaForecastBuyMetric, quotaForecastUrgentMetric, quotaForecastDataMetric} {
			require.Equal(t, 1, requiredOpsAlertBreaches(&OpsAlertRule{MetricType: metric, SustainedMinutes: 1}, interval))
		}
	}
	require.Equal(t, 4, requiredOpsAlertBreaches(&OpsAlertRule{MetricType: "error_rate", SustainedMinutes: 1}, 15*time.Second))
}

func TestQuotaForecastAlertRejectsExpiredConfirmationAndMixedRisks(t *testing.T) {
	now := time.Date(2026, 12, 25, 8, 0, 0, 0, time.UTC)
	settings := QuotaForecastSettings{ScopeID: "scope", PolicyID: "policy"}
	count := 1
	makeRun := func(at time.Time) QuotaForecastRun {
		return QuotaForecastRun{ScopeID: "scope", PolicyID: "policy", BucketAt: at, ModelVersion: 1,
			Report: &QuotaForecastReport{State: "ready", ScopeID: "scope", PolicyID: "policy", AsOf: at, ValidUntil: at.Add(45 * time.Minute),
				Decision: QuotaForecastDecision{RecommendedAccounts: &count}}}
	}
	current, previous := makeRun(now.Add(-35*time.Minute)), makeRun(now.Add(-50*time.Minute))
	_, ok, _ := quotaForecastMetricValue(quotaForecastBuyMetric, settings, []QuotaForecastRun{current, previous}, now)
	require.False(t, ok, "an expired preceding result cannot confirm a purchase or resolution")
	current, previous = makeRun(now), makeRun(now.Add(-15*time.Minute))
	current.Report.ShortRisk, previous.Report.BlockedRisk = true, true
	_, ok, _ = quotaForecastMetricValue(quotaForecastUrgentMetric, settings, []QuotaForecastRun{current, previous}, now)
	require.False(t, ok, "different risk causes cannot confirm each other")
	previous.Report.ShortRisk = true
	value, ok, _ := quotaForecastMetricValue(quotaForecastUrgentMetric, settings, []QuotaForecastRun{current, previous}, now)
	require.True(t, ok)
	require.Equal(t, float64(1), value)
}
