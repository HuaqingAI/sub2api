package service

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/google/uuid"
)

const (
	quotaForecastLockKey = "ops:openai_quota_forecast:v1"
	quotaForecastTimeout = 2 * time.Minute
	quotaForecastHistory = 170 * time.Hour
)

// Forecasting reads a bounded local account page and may fill stale snapshots
// through the dedicated read-only quota endpoint. It never sends a synthetic
// model request or changes account scheduling state.
type OpenAIQuotaForecastJob struct {
	service    *OpenAIQuotaForecastService
	ops        *OpsService
	accounts   AccountRepository
	pager      OAuthRefreshCandidatePager
	quota      quotaForecastQuotaReader
	settings   *SettingService
	heartbeats OpsRepository
	locks      LeaderLockCache
	db         *sql.DB
	location   *time.Location
	ctx        context.Context
	cancel     context.CancelFunc
	probeMu    sync.Mutex
	probeAt    map[int64]time.Time
	startOnce  sync.Once
	wg         sync.WaitGroup
}

type quotaForecastQuotaReader interface {
	QueryUsage(context.Context, int64) (*OpenAIQuotaUsage, error)
}

func NewOpenAIQuotaForecastJob(s *OpenAIQuotaForecastService, ops *OpsService, accounts AccountRepository, settings *SettingService, opsRepo OpsRepository, locks LeaderLockCache, db *sql.DB, cfg *config.Config) *OpenAIQuotaForecastJob {
	loc := time.UTC
	if cfg != nil && cfg.Timezone != "" {
		if parsed, err := time.LoadLocation(cfg.Timezone); err == nil {
			loc = parsed
		}
	}
	pager, _ := accounts.(OAuthRefreshCandidatePager)
	ctx, cancel := context.WithCancel(context.Background())
	if cfg != nil && !cfg.Ops.Enabled {
		cancel()
	}
	return &OpenAIQuotaForecastJob{service: s, ops: ops, accounts: accounts, pager: pager, settings: settings,
		heartbeats: opsRepo, locks: locks, db: db, location: loc, ctx: ctx, cancel: cancel,
		probeAt: make(map[int64]time.Time)}
}

// SetQuotaService attaches the read-only upstream quota reader. It is kept as
// a setter so isolated forecast tests can continue to use a local pager only.
func (j *OpenAIQuotaForecastJob) SetQuotaService(quota quotaForecastQuotaReader) {
	if j != nil {
		j.quota = quota
	}
}

func (j *OpenAIQuotaForecastJob) Start() {
	if j == nil || j.service == nil || j.ops == nil || j.ctx.Err() != nil {
		return
	}
	j.startOnce.Do(func() {
		j.wg.Add(1)
		go j.loop()
	})
}

func (j *OpenAIQuotaForecastJob) Stop() {
	if j == nil {
		return
	}
	j.startOnce.Do(func() {})
	j.cancel()
	j.wg.Wait()
}

func (j *OpenAIQuotaForecastJob) loop() {
	defer j.wg.Done()
	for j.ctx.Err() == nil {
		j.runOnce()
		// Align to UTC quarter hours even after a restart or a slow batch.
		now := time.Now().UTC()
		timer := time.NewTimer(now.Truncate(quotaForecastInterval).Add(quotaForecastInterval).Sub(now))
		select {
		case <-j.ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (j *OpenAIQuotaForecastJob) runOnce() {
	ctx, cancel := context.WithTimeout(j.ctx, quotaForecastTimeout)
	defer cancel()
	started := time.Now().UTC()
	defer func() {
		if recover() != nil {
			// Never serialize a panic value: the pager handles credentials.
			j.recordHeartbeat(started, nil, "internal_error")
		}
	}()
	run, failedStage := j.compute(ctx)
	if run != nil || failedStage != "" {
		j.recordHeartbeat(started, run, failedStage)
	}
}

const quotaForecastProbeInterval = 45 * time.Minute

func (j *OpenAIQuotaForecastJob) probeDue(accountID int64, now time.Time) bool {
	if accountID <= 0 {
		return false
	}
	j.probeMu.Lock()
	defer j.probeMu.Unlock()
	if last, ok := j.probeAt[accountID]; ok && now.Sub(last) < quotaForecastProbeInterval {
		return false
	}
	return true
}

func (j *OpenAIQuotaForecastJob) markProbed(accountID int64, now time.Time) {
	j.probeMu.Lock()
	j.probeAt[accountID] = now
	j.probeMu.Unlock()
}

// refreshQuotaSnapshots fills gaps caused by low traffic. The forecast job
// still persists only local projections; this bounded read uses the existing
// GET /wham/usage quota endpoint and never sends a synthetic model request.
func (j *OpenAIQuotaForecastJob) refreshQuotaSnapshots(ctx context.Context, cfg QuotaForecastSettings, accounts []Account, now time.Time) {
	if j == nil || j.quota == nil || j.accounts == nil || len(accounts) == 0 {
		return
	}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for i := range accounts {
		a := &accounts[i]
		if a.ID <= 0 || !a.IsOpenAIOAuth() || a.IsShadow() || !a.IsActive() || !a.Schedulable ||
			a.QuotaDimensionOrDefault() != QuotaDimensionGlobal ||
			NormalizeQuotaForecastPlan(a.GetCredential("plan_type")) != cfg.PlanKey || !j.probeDue(a.ID, now) {
			continue
		}
		wg.Add(1)
		go func(account *Account) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			usage, err := j.quota.QueryUsage(WithScopedAdminAccountOperation(ctx, "accounts.usage.read"), account.ID)
			if err != nil || usage == nil {
				return
			}
			observed := now
			if usage.FetchedAt > 0 {
				observed = time.Unix(usage.FetchedAt, 0).UTC()
			}
			updates := buildOpenAIAutoResetUsageUpdates(usage, observed)
			if len(updates) == 0 {
				return
			}
			if err := j.accounts.UpdateExtra(ctx, account.ID, updates); err != nil {
				return
			}
			j.markProbed(account.ID, now)
			if account.Extra == nil {
				account.Extra = make(map[string]any, len(updates))
			}
			for key, value := range updates {
				account.Extra[key] = value
			}
		}(a)
	}
	wg.Wait()
}

// (nil,"") means disabled, another owner, or an already completed slot.
// Failed stages are a closed list so no raw credential or database error can
// escape into the operator-facing heartbeat.
func (j *OpenAIQuotaForecastJob) compute(ctx context.Context) (*QuotaForecastRun, string) {
	if !j.ops.IsMonitoringEnabled(ctx) || ctx.Err() != nil {
		return nil, ""
	}
	cfg, err := j.service.GetSettings(ctx)
	if err != nil {
		return nil, "settings"
	}
	if cfg.Mode == "off" {
		return nil, ""
	}
	release, ok := tryAcquireSingletonLeaderLock(ctx, j.locks, j.db, quotaForecastLockKey, uuid.NewString(), 2*quotaForecastTimeout)
	if !ok {
		return nil, ""
	}
	defer release()

	now := j.service.now().UTC()
	bucket := now.Truncate(quotaForecastInterval)
	store := j.service.store
	if store == nil {
		return nil, "store"
	}
	latest, err := store.LatestRuns(ctx, cfg.ScopeID, cfg.PolicyID, 1, false)
	if err != nil {
		return nil, "latest"
	}
	if len(latest) > 0 && !latest[0].BucketAt.Before(bucket) {
		return nil, ""
	}

	history, err := store.History(ctx, cfg.ScopeID, bucket.Add(-quotaForecastHistory))
	if err != nil {
		return nil, "history"
	}
	// Another policy may have generated a batch for this same slot.
	for len(history) > 0 && !history[len(history)-1].BucketAt.Before(bucket) {
		history = history[:len(history)-1]
	}
	var prev []QuotaForecastObservation
	if len(history) > 0 {
		prev = history[len(history)-1].Observations
	}

	valid, err := j.service.validGroup(ctx, cfg.GroupID)
	if err != nil {
		return nil, "group"
	}
	observations := []QuotaForecastObservation{}
	unknownPlanCount := 0
	if valid {
		if j.pager == nil {
			return nil, "pager_missing"
		}
		collector := NewQuotaForecastCollector(*cfg, j.settings.GetAccountSchedulingThresholds(ctx), j.settings.GetOpenAIQuotaAutoPauseSettings(ctx), now, prev)
		options := OAuthRefreshPageOptions{Platforms: []string{PlatformOpenAI}, Limit: 100}
		var pageAccounts []Account
		for {
			if ctx.Err() != nil {
				return nil, "timeout"
			}
			page, err := j.pager.ListOAuthRefreshCandidatePage(ctx, options)
			if err != nil || page == nil {
				return nil, "account_page"
			}
			pageAccounts = append(pageAccounts, page.Accounts...)
			if !page.HasMore {
				break
			}
			if page.NextAfterID <= options.AfterID {
				return nil, "account_cursor"
			}
			options.AfterID = page.NextAfterID
		}
		j.refreshQuotaSnapshots(ctx, *cfg, pageAccounts, now)
		collector.Add(pageAccounts)
		observations = collector.Observations()
		unknownPlanCount = collector.UnknownPlanCount()
	}
	if ctx.Err() != nil {
		return nil, "timeout"
	}
	report := BuildQuotaForecast(*cfg, now, history, observations, j.location)
	if report == nil {
		return nil, "forecast"
	}
	report.Scope.UnknownPlanCount = unknownPlanCount
	if !valid {
		report.Decision.ReasonCodes = append(report.Decision.ReasonCodes, "GROUP_UNAVAILABLE")
	}

	// Recheck after pagination and simulation. Late writes during a concurrent
	// configuration change remain isolated by both version IDs on all reads.
	if ctx.Err() != nil {
		return nil, "timeout"
	}
	current, err := j.service.GetSettings(ctx)
	if err != nil {
		return nil, "settings"
	}
	if !j.ops.IsMonitoringEnabled(ctx) || current.Mode == "off" || current.ScopeID != cfg.ScopeID || current.PolicyID != cfg.PolicyID {
		return nil, ""
	}
	generated := j.service.now().UTC()
	report.ScopeID, report.PolicyID, report.Mode = cfg.ScopeID, cfg.PolicyID, cfg.Mode
	report.BucketAt, report.AsOf, report.GeneratedAt = bucket, now, generated
	report.ValidUntil = now.Add(quotaForecastLifetime)
	run := &QuotaForecastRun{
		ScopeID: cfg.ScopeID, PolicyID: cfg.PolicyID, BucketAt: bucket, AsOf: now, GeneratedAt: generated,
		ModelVersion: QuotaForecastModelVersion, Observations: observations, Report: report,
	}
	if err := store.SaveRun(ctx, run); err != nil {
		return nil, "save"
	}
	return run, ""
}

func (j *OpenAIQuotaForecastJob) recordHeartbeat(started time.Time, run *QuotaForecastRun, failedStage string) {
	if j.heartbeats == nil || j.ctx.Err() != nil {
		return
	}
	now := time.Now().UTC()
	ms := now.Sub(started).Milliseconds()
	input := OpsUpsertJobHeartbeatInput{JobName: "openai_quota_forecast", LastRunAt: &started, LastDurationMs: &ms}
	if failedStage != "" {
		input.LastErrorAt, input.LastError = &now, &failedStage
	} else {
		quality := run.Report.Quality
		summary := fmt.Sprintf("state=%s accounts=%d unknown=%d stale=%d valid_hours_24=%d",
			run.Report.State, len(run.Observations), quality.UnknownCount, quality.StaleCount, quality.ValidHours24)
		input.LastSuccessAt, input.LastResult = &now, &summary
	}
	ctx, cancel := context.WithTimeout(j.ctx, 2*time.Second)
	defer cancel()
	_ = j.heartbeats.UpsertJobHeartbeat(ctx, &input)
}
