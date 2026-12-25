package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/google/uuid"
)

const (
	QuotaForecastModelVersion     = 1
	SettingKeyOpenAIQuotaForecast = "ops_openai_quota_forecast_v1"
	quotaForecastInterval         = 15 * time.Minute
	quotaForecastLifetime         = 45 * time.Minute
)

var errForecastUnavailable = infraerrors.ServiceUnavailable("OPENAI_QUOTA_FORECAST_UNAVAILABLE", "OpenAI quota forecast is unavailable")

// LatestRuns returns newest first and History returns observations in ascending
// order, one per bucket across all policies for the same membership scope.
type QuotaForecastStore interface {
	SaveRun(context.Context, *QuotaForecastRun) error
	LatestRuns(ctx context.Context, scopeID, policyID string, limit int, detail bool) ([]QuotaForecastRun, error)
	History(ctx context.Context, scopeID string, since time.Time) ([]QuotaForecastRun, error)
}

type OpenAIQuotaForecastService struct {
	settings SettingRepository
	store    QuotaForecastStore
	groups   GroupRepository
	now      func() time.Time
}

func NewOpenAIQuotaForecastService(settings SettingRepository, store QuotaForecastStore, groups GroupRepository) *OpenAIQuotaForecastService {
	return &OpenAIQuotaForecastService{settings: settings, store: store, groups: groups, now: time.Now}
}

func defaultQuotaForecastSettings() *QuotaForecastSettings {
	return &QuotaForecastSettings{
		Mode: "off", PlanKey: "pro", LeadHours: 6, SafetyPercent: 20, NewAccountLimitPP: 100,
	}
}

func validateQuotaForecastSettings(in QuotaForecastSettings) error {
	bad := func(message string) error {
		return infraerrors.BadRequest("OPENAI_QUOTA_FORECAST_INVALID_SETTINGS", message)
	}
	switch in.Mode {
	case "off", "observe", "live":
	default:
		return bad("mode must be off, observe or live")
	}
	switch in.PlanKey {
	case "pro", "prolite", "promax", "plus":
	default:
		return bad("unsupported OpenAI plan_key")
	}
	if in.GroupID != nil && *in.GroupID <= 0 {
		return bad("group_id must be positive or null")
	}
	// Positive conditions reject NaN as well as out-of-range inputs.
	if !(in.LeadHours >= 0 && in.LeadHours <= 168) {
		return bad("lead_hours must be between 0 and 168")
	}
	if !(in.SafetyPercent >= 0 && in.SafetyPercent <= 100) {
		return bad("safety_percent must be between 0 and 100")
	}
	if !(in.NewAccountLimitPP > 0 && in.NewAccountLimitPP <= 100) {
		return bad("new_account_limit_pp must be greater than 0 and at most 100")
	}
	return nil
}

func (s *OpenAIQuotaForecastService) GetSettings(ctx context.Context) (*QuotaForecastSettings, error) {
	if s == nil || s.settings == nil {
		return nil, errForecastUnavailable
	}
	raw, err := s.settings.GetValue(ctx, SettingKeyOpenAIQuotaForecast)
	if errors.Is(err, ErrSettingNotFound) {
		return defaultQuotaForecastSettings(), nil
	}
	if err != nil {
		return nil, errForecastUnavailable
	}
	var out QuotaForecastSettings
	if json.Unmarshal([]byte(raw), &out) != nil || validateQuotaForecastSettings(out) != nil ||
		uuid.Validate(out.ScopeID) != nil || uuid.Validate(out.PolicyID) != nil || out.UpdatedAt.IsZero() {
		return nil, errForecastUnavailable
	}
	return &out, nil
}

func (s *OpenAIQuotaForecastService) validGroup(ctx context.Context, id *int64) (bool, error) {
	if id == nil {
		return true, nil
	}
	if s.groups == nil {
		return false, errForecastUnavailable
	}
	group, err := s.groups.GetByIDLite(ctx, *id)
	if errors.Is(err, ErrGroupNotFound) {
		return false, nil
	}
	if err != nil {
		return false, errForecastUnavailable
	}
	return group != nil && group.IsActive() && group.Platform == PlatformOpenAI, nil
}

func (s *OpenAIQuotaForecastService) UpdateSettings(ctx context.Context, in QuotaForecastSettings) (*QuotaForecastSettings, error) {
	in.Mode = strings.TrimSpace(in.Mode)
	in.PlanKey = NormalizeQuotaForecastPlan(in.PlanKey)
	if err := validateQuotaForecastSettings(in); err != nil {
		return nil, err
	}
	previous, err := s.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	if in.Mode != "off" {
		valid, err := s.validGroup(ctx, in.GroupID)
		if err != nil {
			return nil, err
		}
		if !valid {
			return nil, infraerrors.BadRequest("OPENAI_QUOTA_FORECAST_INVALID_GROUP", "group_id must reference an active OpenAI group")
		}
	}
	// Server-owned metadata is never accepted from the request. Changing policy
	// invalidates recommendations but retains observations across the switch.
	in.ScopeID = previous.ScopeID
	if in.ScopeID == "" || !quotaForecastSameGroup(in.GroupID, previous.GroupID) || in.PlanKey != previous.PlanKey {
		in.ScopeID = uuid.NewString()
	} else if in.Mode == previous.Mode && in.LeadHours == previous.LeadHours &&
		in.SafetyPercent == previous.SafetyPercent && in.NewAccountLimitPP == previous.NewAccountLimitPP {
		return previous, nil
	}
	in.PolicyID = uuid.NewString()
	in.UpdatedAt = s.now().UTC()
	raw, err := json.Marshal(in)
	if err != nil || s.settings.Set(ctx, SettingKeyOpenAIQuotaForecast, string(raw)) != nil {
		return nil, errForecastUnavailable
	}
	return s.GetSettings(ctx)
}

func (s *OpenAIQuotaForecastService) GetReport(ctx context.Context, detail bool) (*QuotaForecastReport, error) {
	cfg, runs, err := s.readCurrent(ctx, 1, detail)
	if err != nil {
		return nil, err
	}
	if len(runs) > 0 {
		return runs[0].Report, nil
	}
	state := "warming_up"
	if cfg.Mode == "off" {
		state = "off"
	}
	return &QuotaForecastReport{
		Mode: cfg.Mode, ScopeID: cfg.ScopeID, PolicyID: cfg.PolicyID, State: state,
		Scope:    QuotaForecastScope{GroupID: cfg.GroupID, PlanKey: cfg.PlanKey},
		Decision: QuotaForecastDecision{Action: "review", ReasonCodes: []string{}},
		Quality:  QuotaForecastQuality{Confidence: "low"},
	}, nil
}

// RecentRuns is the shared read path for alerts. Older runs are evidence of
// consecutive batches. Only the latest decision is actionable at read time.
func (s *OpenAIQuotaForecastService) RecentRuns(ctx context.Context, limit int) (*QuotaForecastSettings, []QuotaForecastRun, error) {
	return s.readCurrent(ctx, limit, false)
}

func (s *OpenAIQuotaForecastService) readCurrent(ctx context.Context, limit int, detail bool) (*QuotaForecastSettings, []QuotaForecastRun, error) {
	cfg, err := s.GetSettings(ctx)
	if err != nil || cfg.Mode == "off" {
		return cfg, nil, err
	}
	if s.store == nil {
		return nil, nil, errForecastUnavailable
	}
	runs, err := s.store.LatestRuns(ctx, cfg.ScopeID, cfg.PolicyID, limit, detail)
	if err != nil {
		return nil, nil, errForecastUnavailable
	}
	for i := range runs {
		r := &runs[i]
		if r.Report == nil || r.ScopeID != cfg.ScopeID || r.PolicyID != cfg.PolicyID || r.ModelVersion != QuotaForecastModelVersion {
			return nil, nil, errForecastUnavailable
		}
	}
	if len(runs) > 0 {
		report := *runs[0].Report
		report.refreshForecastDecision(s.now().UTC())
		runs[0].Report = &report
	}
	return cfg, runs, nil
}

func (r *QuotaForecastReport) refreshForecastDecision(now time.Time) {
	var reason string
	switch {
	case r.AsOf.IsZero() || r.AsOf.After(now) || !now.Before(r.ValidUntil):
		r.State = "stale"
		r.Decision.Action = "review"
		reason = "REPORT_STALE"
	case r.Decision.OrderBy != nil && !r.Decision.OrderBy.Before(r.AsOf) && now.After(*r.Decision.OrderBy):
		// A deadline that had already passed at calculation time was handled
		// by the engine's post-arrival simulation. Only invalidate new crossings.
		r.Decision.Action = "urgent"
		reason = "ORDER_DEADLINE_PASSED"
	default:
		return
	}
	r.Decision.ReasonCodes = append(r.Decision.ReasonCodes, reason)
	r.Decision.RecommendedAccounts = nil
	r.Decision.MinAccounts = nil
	r.Decision.MaxAccounts = nil
	r.Base.RecommendedAccounts = nil
	r.Buffered.RecommendedAccounts = nil
}
