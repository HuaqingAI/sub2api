package service

import (
	"context"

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
