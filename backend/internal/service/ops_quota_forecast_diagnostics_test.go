package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

// Only the narrow read methods are implemented. Calling any write, upstream
// refresh, or report lookup through these dependencies would panic.
type forecastDiagnosticStore struct {
	QuotaForecastStore
	history func(context.Context, string, time.Time) ([]QuotaForecastRun, error)
}

func (s forecastDiagnosticStore) History(ctx context.Context, scopeID string, since time.Time) ([]QuotaForecastRun, error) {
	return s.history(ctx, scopeID, since)
}

type forecastDiagnosticThresholds struct {
	SettingRepository
}

func (forecastDiagnosticThresholds) GetValue(_ context.Context, key string) (string, error) {
	if key != SettingKeyAccountSchedulingThresholds {
		return "", errors.New("unexpected setting")
	}
	return `{"openai":85}`, nil
}

func TestQuotaForecastDiagnosticsReadOnlyPages(t *testing.T) {
	ctx := context.Background()
	job, _, pager := forecastJobFixture(t)
	svc := job.service
	cfg, err := svc.GetSettings(ctx)
	require.NoError(t, err)
	settings, ok := svc.settings.(*forecastTestSettingsRepo)
	require.True(t, ok)
	writes := settings.writes
	now := svc.now()
	bucket := now.Truncate(quotaForecastInterval)
	reads := 0
	svc.store = forecastDiagnosticStore{history: func(ctx context.Context, scopeID string, since time.Time) ([]QuotaForecastRun, error) {
		reads++
		require.Equal(t, cfg.ScopeID, scopeID)
		require.Equal(t, bucket.Add(-26*time.Hour), since)
		require.NoError(t, ctx.Err())
		return []QuotaForecastRun{{
			ScopeID: cfg.ScopeID, PolicyID: cfg.PolicyID, ModelVersion: QuotaForecastModelVersion,
			BucketAt: bucket, AsOf: bucket, GeneratedAt: bucket, Observations: []QuotaForecastObservation{},
		}}, nil
	}}
	ops := &OpsService{quotaForecast: svc, accountRepo: pager, settingRepo: forecastDiagnosticThresholds{}}
	ops.storeAdvancedSettingsSnapshot(&OpsAdvancedSettings{
		OpenAIAccountQuotaAutoPause: OpsOpenAIAccountQuotaAutoPauseSettings{DefaultThreshold5h: .7},
	})
	calls := 0
	pager.page = func(ctx context.Context, opts OAuthRefreshPageOptions) (*OAuthRefreshCandidatePage, error) {
		calls++
		deadline, ok := ctx.Deadline()
		require.True(t, ok)
		require.LessOrEqual(t, time.Until(deadline), 15*time.Second)
		require.Equal(t, []string{PlatformOpenAI}, opts.Platforms)
		require.Equal(t, 100, opts.Limit)
		require.False(t, opts.ActiveOnly || opts.RequireRefreshToken || opts.IncludeSetupToken || opts.ExcludeRetryCooldown)
		if calls == 1 {
			require.Zero(t, opts.AfterID)
			account := forecastSourceAccount(1, now)
			account.Extra["unrelated"] = "privateMetadata"
			other := forecastSourceAccount(2, now)
			other.Credentials["plan_type"] = "plus"
			return &OAuthRefreshCandidatePage{Accounts: []Account{account, other}, NextAfterID: 100, HasMore: true}, nil
		}
		require.Equal(t, int64(100), opts.AfterID)
		disabled := forecastSourceAccount(101, now)
		disabled.Schedulable = false
		return &OAuthRefreshCandidatePage{Accounts: []Account{disabled}}, nil
	}
	report, err := ops.GetOpenAIQuotaForecastDiagnostics(ctx)
	require.NoError(t, err)
	require.Equal(t, *cfg, report.Settings)
	require.Equal(t, 105, report.History.ExpectedSlots)
	require.Equal(t, 1, report.History.RecordedSlots)
	require.Len(t, report.Accounts, 2)
	require.Equal(t, int64(1), report.Accounts[0].AccountID)
	require.Equal(t, 85.0, report.Accounts[0].SevenDay.Current.LimitPP)
	require.Equal(t, 70.0, report.Accounts[0].FiveHour.Current.LimitPP)
	require.Equal(t, int64(101), report.Accounts[1].AccountID)
	require.Equal(t, "disabled", report.Accounts[1].Status)
	require.Equal(t, 1, reads)
	require.Equal(t, 2, calls)
	require.Equal(t, writes, settings.writes)
	raw, err := json.Marshal(report)
	require.NoError(t, err)
	for _, forbidden := range []string{"secretToken", "privateMetadata", "credentials", "access_token"} {
		require.NotContains(t, string(raw), forbidden)
	}
}

func TestQuotaForecastDiagnosticsWhenOff(t *testing.T) {
	now, _ := quotaForecastExample()
	settings := &forecastTestSettingsRepo{}
	svc := NewOpenAIQuotaForecastService(settings, nil, nil)
	svc.now = func() time.Time { return now }
	reads := 0
	pager := &forecastTestPager{page: func(context.Context, OAuthRefreshPageOptions) (*OAuthRefreshCandidatePage, error) {
		reads++
		return &OAuthRefreshCandidatePage{Accounts: []Account{forecastSourceAccount(1, now)}}, nil
	}}
	ops := &OpsService{quotaForecast: svc, accountRepo: pager}
	ops.SetMonitoringEnabled(false)
	report, err := ops.GetOpenAIQuotaForecastDiagnostics(context.Background())
	require.ErrorIs(t, err, ErrOpsDisabled)
	require.Nil(t, report)
	require.Zero(t, reads)

	// The default off configuration has no UUID, history or background job.
	ops.SetMonitoringEnabled(true)
	report, err = ops.GetOpenAIQuotaForecastDiagnostics(context.Background())
	require.NoError(t, err)
	require.Equal(t, "off", report.Settings.Mode)
	require.Zero(t, report.History.RecordedSlots)
	require.Len(t, report.Accounts, 1)
	require.Equal(t, 1, reads)
	require.Zero(t, settings.writes)

	// A previously configured group may no longer be active. Keep the
	// membership filter and existing history available for investigation.
	groupID := int64(42)
	cfg := defaultQuotaForecastSettings()
	cfg.GroupID = &groupID
	saved, err := svc.UpdateSettings(context.Background(), *cfg)
	require.NoError(t, err)
	svc.store = forecastDiagnosticStore{history: func(_ context.Context, scopeID string, _ time.Time) ([]QuotaForecastRun, error) {
		require.Equal(t, saved.ScopeID, scopeID)
		return []QuotaForecastRun{{
			ScopeID: scopeID, PolicyID: saved.PolicyID, ModelVersion: QuotaForecastModelVersion,
			BucketAt: now, AsOf: now, GeneratedAt: now, Observations: []QuotaForecastObservation{},
		}}, nil
	}}
	pager.page = func(context.Context, OAuthRefreshPageOptions) (*OAuthRefreshCandidatePage, error) {
		member := forecastSourceAccount(2, now)
		member.GroupIDs = []int64{groupID}
		return &OAuthRefreshCandidatePage{Accounts: []Account{forecastSourceAccount(1, now), member}}, nil
	}
	report, err = ops.GetOpenAIQuotaForecastDiagnostics(context.Background())
	require.NoError(t, err)
	require.Equal(t, 1, report.History.RecordedSlots)
	require.Len(t, report.Accounts, 1)
	require.Equal(t, int64(2), report.Accounts[0].AccountID)
	require.Equal(t, 1, settings.writes)
}

func TestQuotaForecastDiagnosticsNeverServePartialResults(t *testing.T) {
	for _, reason := range []string{"history", "page", "nil page", "cursor", "cancel", "scope", "policy", "monitoring"} {
		t.Run(reason, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			job, store, pager := forecastJobFixture(t)
			ops := &OpsService{quotaForecast: job.service, accountRepo: pager}
			if reason == "history" {
				store.historyErr = errors.New("sensitive history details")
			}
			pager.page = func(_ context.Context, opts OAuthRefreshPageOptions) (*OAuthRefreshCandidatePage, error) {
				require.NotEqual(t, "history", reason)
				if opts.AfterID == 0 {
					return &OAuthRefreshCandidatePage{Accounts: []Account{forecastSourceAccount(1, job.service.now())}, HasMore: true, NextAfterID: 100}, nil
				}
				switch reason {
				case "page":
					return nil, errors.New("sensitive pager details")
				case "nil page":
					return nil, nil
				case "cursor":
					return &OAuthRefreshCandidatePage{HasMore: true, NextAfterID: opts.AfterID}, nil
				case "cancel":
					cancel()
				case "scope", "policy":
					cfg, err := job.service.GetSettings(ctx)
					require.NoError(t, err)
					if reason == "scope" {
						cfg.PlanKey = "plus"
					} else {
						cfg.SafetyPercent++
					}
					_, err = job.service.UpdateSettings(ctx, *cfg)
					require.NoError(t, err)
				case "monitoring":
					ops.SetMonitoringEnabled(false)
				}
				return &OAuthRefreshCandidatePage{}, nil
			}
			report, err := ops.GetOpenAIQuotaForecastDiagnostics(ctx)
			require.Nil(t, report)
			require.Error(t, err)
			require.NotContains(t, err.Error(), "sensitive")
			require.Empty(t, store.saved)
			switch reason {
			case "scope", "policy":
				require.True(t, infraerrors.IsConflict(err))
			case "monitoring":
				require.ErrorIs(t, err, ErrOpsDisabled)
			default:
				require.True(t, infraerrors.IsServiceUnavailable(err))
			}
		})
	}
}
