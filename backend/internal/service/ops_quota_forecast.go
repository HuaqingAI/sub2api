package service

import (
	"context"
	"errors"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

func (s *OpsService) quotaForecastService(ctx context.Context) (*OpenAIQuotaForecastService, error) {
	if s == nil {
		return nil, infraerrors.ServiceUnavailable("QUOTA_FORECAST_UNAVAILABLE", "Quota forecast is unavailable")
	}
	if err := s.RequireMonitoringEnabled(ctx); err != nil {
		return nil, err
	}
	if s.quotaForecast == nil {
		return nil, infraerrors.ServiceUnavailable("QUOTA_FORECAST_UNAVAILABLE", "Quota forecast is unavailable")
	}
	return s.quotaForecast, nil
}

func (s *OpsService) GetOpenAIQuotaForecastSettings(ctx context.Context) (*QuotaForecastSettings, error) {
	forecast, err := s.quotaForecastService(ctx)
	if err != nil {
		return nil, err
	}
	return forecast.GetSettings(ctx)
}

func (s *OpsService) UpdateOpenAIQuotaForecastSettings(ctx context.Context, input QuotaForecastSettings) (*QuotaForecastSettings, error) {
	forecast, err := s.quotaForecastService(ctx)
	if err != nil {
		return nil, err
	}
	return forecast.UpdateSettings(ctx, input)
}

func (s *OpsService) GetOpenAIQuotaForecast(ctx context.Context, detail bool) (*QuotaForecastReport, error) {
	forecast, err := s.quotaForecastService(ctx)
	if err != nil {
		return nil, err
	}
	return forecast.GetReport(ctx, detail)
}

// GetOpenAIQuotaForecastDiagnostics only reads local evidence. Even when the
// job is off, administrators can inspect the current scope without starting it.
func (s *OpsService) GetOpenAIQuotaForecastDiagnostics(ctx context.Context) (*QuotaForecastDiagnostics, error) {
	forecast, err := s.quotaForecastService(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	pager, ok := s.accountRepo.(OAuthRefreshCandidatePager)
	if !ok || ctx.Err() != nil {
		return nil, errForecastUnavailable
	}
	cfg, err := forecast.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	thresholds, err := s.quotaForecastDiagnosticThresholds(ctx)
	if err != nil {
		return nil, err
	}
	autoPause := s.OpsAdvancedSettingsSnapshot().OpenAIAccountQuotaAutoPause
	now := forecast.now().UTC()
	var history []QuotaForecastRun
	// A never-configured forecast has no scope UUID to query.
	if cfg.ScopeID != "" {
		if forecast.store == nil || ctx.Err() != nil {
			return nil, errForecastUnavailable
		}
		since := now.Truncate(quotaForecastInterval).Add(-quotaForecastDiagnosticsLookback)
		history, err = forecast.store.History(ctx, cfg.ScopeID, since)
		if err != nil || ctx.Err() != nil {
			return nil, errForecastUnavailable
		}
	}
	builder := NewQuotaForecastDiagnosticsBuilder(*cfg, now, history, thresholds, autoPause)
	if err := readQuotaForecastDiagnosticPages(ctx, pager, builder); err != nil {
		return nil, err
	}
	report := builder.Build()
	// The configuration can change while the history and pages are loading.
	// Do not serve a mixture of scopes or label old evidence with a new policy.
	current, err := forecast.GetSettings(ctx)
	if err != nil || ctx.Err() != nil {
		return nil, errForecastUnavailable
	}
	if err := s.RequireMonitoringEnabled(ctx); err != nil {
		return nil, err
	}
	if current.ScopeID != cfg.ScopeID || current.PolicyID != cfg.PolicyID {
		return nil, infraerrors.Conflict("OPENAI_QUOTA_FORECAST_SETTINGS_CHANGED", "Quota forecast settings changed. Reload the diagnostics.")
	}
	return report, nil
}

func (s *OpsService) quotaForecastDiagnosticThresholds(ctx context.Context) (map[string]int, error) {
	if s.settingRepo == nil {
		return defaultAccountSchedulingThresholds(), nil
	}
	raw, err := s.settingRepo.GetValue(ctx, SettingKeyAccountSchedulingThresholds)
	if errors.Is(err, ErrSettingNotFound) {
		return defaultAccountSchedulingThresholds(), nil
	}
	if err != nil {
		return nil, errForecastUnavailable
	}
	thresholds, err := parseAccountSchedulingThresholdsSetting(raw)
	if err != nil {
		return nil, errForecastUnavailable
	}
	return thresholds, nil
}

func readQuotaForecastDiagnosticPages(ctx context.Context, pager OAuthRefreshCandidatePager, builder *QuotaForecastDiagnosticsBuilder) error {
	options := OAuthRefreshPageOptions{Platforms: []string{PlatformOpenAI}, Limit: 100}
	for ctx.Err() == nil {
		page, err := pager.ListOAuthRefreshCandidatePage(ctx, options)
		if err != nil || page == nil || ctx.Err() != nil || len(page.Accounts) > options.Limit {
			return errForecastUnavailable
		}
		builder.Add(page.Accounts)
		if !page.HasMore {
			return nil
		}
		if page.NextAfterID <= options.AfterID {
			return errForecastUnavailable
		}
		options.AfterID = page.NextAfterID
	}
	return errForecastUnavailable
}
