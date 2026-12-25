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
	quotaForecastTimeout = time.Minute
	quotaForecastHistory = 170 * time.Hour
)

// The only account dependency is a bounded, local, read-only page. There is
// deliberately no gateway, token refresher or live quota client in this job.
type OpenAIQuotaForecastJob struct {
	service    *OpenAIQuotaForecastService
	ops        *OpsService
	pager      OAuthRefreshCandidatePager
	settings   *SettingService
	heartbeats OpsRepository
	locks      LeaderLockCache
	db         *sql.DB
	location   *time.Location
	ctx        context.Context
	cancel     context.CancelFunc
	startOnce  sync.Once
	wg         sync.WaitGroup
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
	return &OpenAIQuotaForecastJob{service: s, ops: ops, pager: pager, settings: settings,
		heartbeats: opsRepo, locks: locks, db: db, location: loc, ctx: ctx, cancel: cancel}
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
		for {
			if ctx.Err() != nil {
				return nil, "timeout"
			}
			page, err := j.pager.ListOAuthRefreshCandidatePage(ctx, options)
			if err != nil || page == nil {
				return nil, "account_page"
			}
			collector.Add(page.Accounts)
			if !page.HasMore {
				break
			}
			if page.NextAfterID <= options.AfterID {
				return nil, "account_cursor"
			}
			options.AfterID = page.NextAfterID
		}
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
