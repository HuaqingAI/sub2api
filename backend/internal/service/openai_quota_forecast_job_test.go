package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

// All unimplemented account methods panic. A forecast may only use the local pager.
type forecastTestPager struct {
	AccountRepository
	page    func(context.Context, OAuthRefreshPageOptions) (*OAuthRefreshCandidatePage, error)
	updates map[int64]map[string]any
}

func (p *forecastTestPager) ListOAuthRefreshCandidatePage(ctx context.Context, o OAuthRefreshPageOptions) (*OAuthRefreshCandidatePage, error) {
	return p.page(ctx, o)
}

func (p *forecastTestPager) UpdateExtra(_ context.Context, id int64, updates map[string]any) error {
	if p.updates == nil {
		p.updates = make(map[int64]map[string]any)
	}
	p.updates[id] = updates
	return nil
}

type forecastQuotaReader struct {
	usage *OpenAIQuotaUsage
	calls int
}

func (r *forecastQuotaReader) QueryUsage(context.Context, int64) (*OpenAIQuotaUsage, error) {
	r.calls++
	return r.usage, nil
}

type forecastTestLock struct {
	acquired bool
	owner    string
	released int
}

func (l *forecastTestLock) TryAcquireLeaderLock(_ context.Context, _ string, owner string, _ time.Duration) (bool, error) {
	if l.acquired {
		return false, nil
	}
	l.acquired, l.owner = true, owner
	return true, nil
}
func (l *forecastTestLock) ReleaseLeaderLock(_ context.Context, _ string, owner string) error {
	if owner != l.owner {
		return errors.New("not owner")
	}
	l.acquired = false
	l.released++
	return nil
}

func forecastJobFixture(t *testing.T) (*OpenAIQuotaForecastJob, *forecastTestRunStore, *forecastTestPager) {
	t.Helper()
	store := &forecastTestRunStore{}
	svc := NewOpenAIQuotaForecastService(&forecastTestSettingsRepo{}, store, nil)
	svc.now = func() time.Time { return time.Date(2026, 12, 25, 1, 18, 0, 0, time.UTC) }
	cfg := defaultQuotaForecastSettings()
	cfg.Mode = "observe"
	_, err := svc.UpdateSettings(context.Background(), *cfg)
	require.NoError(t, err)
	pager := &forecastTestPager{}
	job := NewOpenAIQuotaForecastJob(svc, &OpsService{}, pager, nil, nil, nil, nil, nil)
	t.Cleanup(job.Stop)
	return job, store, pager
}

func TestOpenAIQuotaForecastJobCompleteSlotsOnly(t *testing.T) {
	job, store, pager := forecastJobFixture(t)
	lock := &forecastTestLock{acquired: true}
	job.locks = lock
	job.runOnce()
	require.Zero(t, store.latestReads)
	lock.acquired = false
	calls := 0
	pager.page = func(_ context.Context, opts OAuthRefreshPageOptions) (*OAuthRefreshCandidatePage, error) {
		calls++
		require.Equal(t, []string{PlatformOpenAI}, opts.Platforms)
		require.Equal(t, 100, opts.Limit)
		require.False(t, opts.ActiveOnly || opts.RequireRefreshToken || opts.IncludeSetupToken || opts.ExcludeRetryCooldown)
		if opts.AfterID == 100 {
			// An exact multiple of the page size produces a final empty page.
			return &OAuthRefreshCandidatePage{}, nil
		}
		require.Zero(t, opts.AfterID)
		// Concurrent deletion may reduce the hydrated set to fewer rows.
		a := Account{
			ID: 9, Type: AccountTypeOAuth, Platform: PlatformOpenAI, Status: StatusActive, Schedulable: true,
			Credentials: map[string]any{"plan_type": "pro", "access_token": "sensitive-token"},
			Extra: map[string]any{"private": "sensitive-data", "codex_usage_updated_at": job.service.now().Format(time.RFC3339),
				"codex_7d_used_percent": 36, "codex_7d_reset_after_seconds": 226800},
		}
		unknown := Account{ID: 10, Type: AccountTypeOAuth, Platform: PlatformOpenAI}
		return &OAuthRefreshCandidatePage{Accounts: []Account{a, unknown}, NextAfterID: 100, HasMore: true}, nil
	}
	job.runOnce()
	require.Len(t, store.saved, 1)
	run := store.saved[0]
	require.Len(t, run.Observations, 1)
	require.Equal(t, 1, run.Report.Scope.UnknownPlanCount)
	require.Equal(t, int64(9), run.Observations[0].AccountID)
	require.Equal(t, 15, run.BucketAt.Minute())
	require.Equal(t, 18, run.AsOf.Minute())
	require.Equal(t, run.AsOf.Add(45*time.Minute), run.Report.ValidUntil)
	require.Nil(t, run.Report.Decision.RecommendedAccounts)
	data, err := json.Marshal(run)
	require.NoError(t, err)
	require.NotContains(t, string(data), "sensitive")
	job.runOnce()
	require.Len(t, store.saved, 1)
	require.Equal(t, 2, calls)
	require.Equal(t, 2, lock.released)
}

func TestOpenAIQuotaForecastJobSkipsPartialOrInvalidatedBatches(t *testing.T) {
	job, store, pager := forecastJobFixture(t)
	ctx := context.Background()
	store.historyErr = errors.New("bad history")
	_, stage := job.compute(ctx)
	require.Equal(t, "history", stage)
	store.historyErr = nil
	pager.page = func(_ context.Context, opts OAuthRefreshPageOptions) (*OAuthRefreshCandidatePage, error) {
		if opts.AfterID == 0 {
			return &OAuthRefreshCandidatePage{NextAfterID: 100, HasMore: true}, nil
		}
		return nil, errors.New("unexpected sensitive connection details")
	}
	_, stage = job.compute(ctx)
	require.Equal(t, "account_page", stage)
	pager.page = func(context.Context, OAuthRefreshPageOptions) (*OAuthRefreshCandidatePage, error) {
		return &OAuthRefreshCandidatePage{HasMore: true}, nil
	}
	_, stage = job.compute(ctx)
	require.Equal(t, "account_cursor", stage)

	pager.page = func(context.Context, OAuthRefreshPageOptions) (*OAuthRefreshCandidatePage, error) {
		updated := defaultQuotaForecastSettings()
		updated.Mode = "live"
		_, err := job.service.UpdateSettings(ctx, *updated)
		require.NoError(t, err)
		return &OAuthRefreshCandidatePage{}, nil
	}
	run, stage := job.compute(ctx)
	require.Empty(t, stage)
	require.Nil(t, run)
	require.Empty(t, store.saved)

	job.ops.SetMonitoringEnabled(false)
	reads := store.latestReads
	job.runOnce()
	require.Equal(t, reads, store.latestReads)
	job.ops.SetMonitoringEnabled(true)
	_, err := job.service.UpdateSettings(ctx, *defaultQuotaForecastSettings())
	require.NoError(t, err)
	job.runOnce()
	require.Equal(t, reads, store.latestReads)
}

func TestOpenAIQuotaForecastJobStopCancelsPaging(t *testing.T) {
	job, store, pager := forecastJobFixture(t)
	started := make(chan struct{})
	pager.page = func(ctx context.Context, _ OAuthRefreshPageOptions) (*OAuthRefreshCandidatePage, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}
	job.Start()
	job.Start()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("forecast job did not start")
	}
	job.Stop()
	require.Empty(t, store.saved)
}

func TestOpenAIQuotaForecastJobRefreshesSnapshotsWithBoundedCadence(t *testing.T) {
	job, _, pager := forecastJobFixture(t)
	reader := &forecastQuotaReader{usage: &OpenAIQuotaUsage{
		FetchedAt: 1798189200,
		RateLimit: &OpenAIRateLimit{
			PrimaryWindow:   &OpenAIRateLimitWindow{UsedPercent: 12, LimitWindowSeconds: 604800, ResetAfterSeconds: 600000},
			SecondaryWindow: &OpenAIRateLimitWindow{UsedPercent: 5, LimitWindowSeconds: 18000, ResetAfterSeconds: 16000},
		},
	}}
	job.SetQuotaService(reader)
	now := time.Unix(1798189200, 0).UTC()
	cfg := QuotaForecastSettings{PlanKey: "pro"}
	account := Account{ID: 9, Type: AccountTypeOAuth, Platform: PlatformOpenAI, Status: StatusActive, Schedulable: true,
		Credentials: map[string]any{"plan_type": "pro"}}
	job.refreshQuotaSnapshots(context.Background(), cfg, []Account{account}, now)
	require.Equal(t, 1, reader.calls)
	require.Equal(t, 12.0, pager.updates[9]["codex_7d_used_percent"])
	require.Equal(t, 5.0, pager.updates[9]["codex_5h_used_percent"])
	job.refreshQuotaSnapshots(context.Background(), cfg, []Account{account}, now.Add(30*time.Minute))
	require.Equal(t, 1, reader.calls)
	job.refreshQuotaSnapshots(context.Background(), cfg, []Account{account}, now.Add(46*time.Minute))
	require.Equal(t, 2, reader.calls)
}

// Keep the cleanup exercise on temporary rows only. Explicit pg_temp
// qualification precludes falling through to any permanent table.
func TestOpenAIQuotaForecastCleanupPostgres(t *testing.T) {
	dsn := os.Getenv("OPENAI_QUOTA_FORECAST_TEST_DSN")
	if dsn == "" {
		t.Skip("set OPENAI_QUOTA_FORECAST_TEST_DSN to run the PostgreSQL cleanup test")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err = db.ExecContext(ctx, "CREATE TEMP TABLE ops_openai_quota_forecast_runs (id BIGSERIAL PRIMARY KEY, bucket_at TIMESTAMPTZ NOT NULL)")
	require.NoError(t, err)
	now := time.Date(2026, 12, 25, 2, 0, 0, 0, time.UTC)
	cutoff := now.AddDate(0, 0, -30)
	_, err = db.ExecContext(ctx, "INSERT INTO pg_temp.ops_openai_quota_forecast_runs (bucket_at) VALUES ($1),($2),($3),($4)", cutoff.Add(-time.Hour), cutoff.Add(-time.Second), cutoff, now)
	require.NoError(t, err)
	deleted, err := opsCleanupRunOne(ctx, db, false, cutoff, "pg_temp.ops_openai_quota_forecast_runs", "bucket_at", false, 1)
	require.NoError(t, err)
	require.EqualValues(t, 2, deleted)
	var earliest, latest time.Time
	err = db.QueryRowContext(ctx, "SELECT MIN(bucket_at),MAX(bucket_at) FROM pg_temp.ops_openai_quota_forecast_runs").Scan(&earliest, &latest)
	require.NoError(t, err)
	require.True(t, earliest.Equal(cutoff))
	require.True(t, latest.Equal(now))
}
