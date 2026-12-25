package service

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type forecastTestSettingsRepo struct {
	SettingRepository
	raw    string
	writes int
}

func (r *forecastTestSettingsRepo) GetValue(_ context.Context, key string) (string, error) {
	if key != SettingKeyOpenAIQuotaForecast {
		return "", errors.New("unexpected key")
	}
	if r.raw == "" {
		return "", ErrSettingNotFound
	}
	return r.raw, nil
}
func (r *forecastTestSettingsRepo) Set(_ context.Context, key, value string) error {
	if key != SettingKeyOpenAIQuotaForecast {
		return errors.New("unexpected key")
	}
	r.raw = value
	r.writes++
	return nil
}

type forecastTestGroupRepo struct {
	GroupRepository
	group *Group
}

func (r *forecastTestGroupRepo) GetByIDLite(_ context.Context, id int64) (*Group, error) {
	if r.group == nil || id != r.group.ID {
		return nil, ErrGroupNotFound
	}
	return r.group, nil
}

type forecastTestRunStore struct {
	saved       []QuotaForecastRun
	history     []QuotaForecastRun
	historyErr  error
	latestReads int
	detail      bool
}

func (s *forecastTestRunStore) SaveRun(_ context.Context, run *QuotaForecastRun) error {
	s.saved = append(s.saved, *run)
	return nil
}
func (s *forecastTestRunStore) LatestRuns(_ context.Context, scope, policy string, limit int, detail bool) ([]QuotaForecastRun, error) {
	s.latestReads++
	s.detail = detail
	var runs []QuotaForecastRun
	for i := len(s.saved) - 1; i >= 0 && len(runs) < limit; i-- {
		r := s.saved[i]
		if r.ScopeID == scope && r.PolicyID == policy {
			runs = append(runs, r)
		}
	}
	return runs, nil
}
func (s *forecastTestRunStore) History(_ context.Context, _ string, _ time.Time) ([]QuotaForecastRun, error) {
	return s.history, s.historyErr
}

func TestOpenAIQuotaForecastSettingsVersions(t *testing.T) {
	ctx := context.Background()
	repo := &forecastTestSettingsRepo{}
	groups := &forecastTestGroupRepo{group: &Group{ID: 8, Status: StatusActive, Platform: PlatformOpenAI}}
	svc := NewOpenAIQuotaForecastService(repo, nil, groups)
	initial, err := svc.GetSettings(ctx)
	require.NoError(t, err)
	require.Equal(t, &QuotaForecastSettings{Mode: "off", PlanKey: "pro", LeadHours: 6, SafetyPercent: 20, NewAccountLimitPP: 100}, initial)
	report, err := svc.GetReport(ctx, false)
	require.NoError(t, err)
	require.Equal(t, "off", report.State)
	require.Zero(t, repo.writes)

	input := *initial
	input.Mode = "observe"
	input.PlanKey = "ChatGPT_Pro"
	input.ScopeID = "ignored"
	input.PolicyID = "ignored"
	observed, err := svc.UpdateSettings(ctx, input)
	require.NoError(t, err)
	require.NoError(t, uuid.Validate(observed.ScopeID))
	require.NoError(t, uuid.Validate(observed.PolicyID))
	require.Equal(t, "pro", observed.PlanKey)
	same, err := svc.UpdateSettings(ctx, input)
	require.NoError(t, err)
	require.Equal(t, observed, same)
	require.Equal(t, 1, repo.writes)

	input.SafetyPercent = 35
	revised, err := svc.UpdateSettings(ctx, input)
	require.NoError(t, err)
	require.Equal(t, observed.ScopeID, revised.ScopeID)
	require.NotEqual(t, observed.PolicyID, revised.PolicyID)
	id := int64(8)
	input.GroupID = &id
	scoped, err := svc.UpdateSettings(ctx, input)
	require.NoError(t, err)
	require.NotEqual(t, revised.ScopeID, scoped.ScopeID)
	require.NotEqual(t, revised.PolicyID, scoped.PolicyID)
	input.PlanKey = "pro_lite"
	switched, err := svc.UpdateSettings(ctx, input)
	require.NoError(t, err)
	require.NotEqual(t, switched.ScopeID, scoped.ScopeID)
	require.Equal(t, "prolite", switched.PlanKey)
	groups.group = nil
	_, err = svc.UpdateSettings(ctx, input)
	require.True(t, infraerrors.IsBadRequest(err))
	input.Mode = "off"
	disabled, err := svc.UpdateSettings(ctx, input)
	require.NoError(t, err)
	require.Equal(t, "off", disabled.Mode)
	require.Equal(t, switched.ScopeID, disabled.ScopeID)
}

func TestOpenAIQuotaForecastInvalidSettings(t *testing.T) {
	repo := &forecastTestSettingsRepo{}
	svc := NewOpenAIQuotaForecastService(repo, nil, &forecastTestGroupRepo{group: &Group{ID: 1, Platform: PlatformAnthropic, Status: StatusActive}})
	for _, mutate := range []func(*QuotaForecastSettings){
		func(s *QuotaForecastSettings) { s.Mode = "auto" },
		func(s *QuotaForecastSettings) { s.GroupID = new(int64) },
		func(s *QuotaForecastSettings) { id := int64(1); s.GroupID = &id },
		func(s *QuotaForecastSettings) { s.PlanKey = "unknown" },
		func(s *QuotaForecastSettings) { s.LeadHours = 169 },
		func(s *QuotaForecastSettings) { s.SafetyPercent = math.NaN() },
		func(s *QuotaForecastSettings) { s.SafetyPercent = -1 },
		func(s *QuotaForecastSettings) { s.NewAccountLimitPP = 0 },
		func(s *QuotaForecastSettings) { s.NewAccountLimitPP = 101 },
	} {
		input := defaultQuotaForecastSettings()
		input.Mode = "live"
		mutate(input)
		_, err := svc.UpdateSettings(context.Background(), *input)
		require.True(t, infraerrors.IsBadRequest(err))
	}
	require.Zero(t, repo.writes)
	repo.raw = "{"
	_, err := svc.GetReport(context.Background(), false)
	require.True(t, infraerrors.IsServiceUnavailable(err))
}

func TestOpenAIQuotaForecastReadFreshness(t *testing.T) {
	ctx := context.Background()
	store := &forecastTestRunStore{}
	svc := NewOpenAIQuotaForecastService(&forecastTestSettingsRepo{}, store, nil)
	now := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return now }
	input := defaultQuotaForecastSettings()
	input.Mode = "live"
	cfg, err := svc.UpdateSettings(ctx, *input)
	require.NoError(t, err)
	report, err := svc.GetReport(ctx, false)
	require.NoError(t, err)
	require.Equal(t, "warming_up", report.State)
	require.Nil(t, report.Decision.RecommendedAccounts)

	deadline := now.Add(3 * time.Minute)
	count := 1
	store.saved = []QuotaForecastRun{{
		ScopeID: cfg.ScopeID, PolicyID: cfg.PolicyID, ModelVersion: QuotaForecastModelVersion, BucketAt: now,
		Report: &QuotaForecastReport{State: "ready", AsOf: now, ValidUntil: now.Add(quotaForecastLifetime),
			Decision: QuotaForecastDecision{Action: "buy", RecommendedAccounts: &count, OrderBy: &deadline}},
	}}
	report, err = svc.GetReport(ctx, true)
	require.NoError(t, err)
	require.True(t, store.detail)
	require.Equal(t, "buy", report.Decision.Action)
	require.Equal(t, 1, *report.Decision.RecommendedAccounts)
	now = deadline.Add(time.Second)
	_, runs, err := svc.RecentRuns(ctx, 4)
	require.NoError(t, err)
	require.False(t, store.detail)
	require.Equal(t, "urgent", runs[0].Report.Decision.Action)
	require.Nil(t, runs[0].Report.Decision.RecommendedAccounts)
	require.NotNil(t, store.saved[0].Report.Decision.RecommendedAccounts)
	now = now.Add(time.Hour)
	report, err = svc.GetReport(ctx, false)
	require.NoError(t, err)
	require.Equal(t, "stale", report.State)
	require.Nil(t, report.Decision.RecommendedAccounts)
	input.LeadHours = 1
	_, err = svc.UpdateSettings(ctx, *input)
	require.NoError(t, err)
	report, err = svc.GetReport(ctx, false)
	require.NoError(t, err)
	require.Equal(t, "warming_up", report.State)
}
