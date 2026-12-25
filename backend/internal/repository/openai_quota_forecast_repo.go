package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

type openAIQuotaForecastRepository struct{ db sqlExecutor }

func NewOpenAIQuotaForecastRepository(db *sql.DB) service.QuotaForecastStore {
	return &openAIQuotaForecastRepository{db: db}
}

func (r *openAIQuotaForecastRepository) SaveRun(ctx context.Context, run *service.QuotaForecastRun) error {
	if run == nil || run.Report == nil || run.Observations == nil {
		return errors.New("incomplete forecast run")
	}
	// Persist typed projections only. Listing summaries never fetches account
	// details, and replays need neither report column.
	summary := *run.Report
	detail := struct {
		Timeline []service.QuotaForecastHour    `json:"timeline"`
		Gaps     []service.QuotaForecastGap     `json:"gaps"`
		Accounts []service.QuotaForecastAccount `json:"accounts"`
	}{summary.Timeline, summary.Gaps, summary.Accounts}
	summary.Timeline, summary.Gaps, summary.Accounts = nil, nil, nil
	observations, err := json.Marshal(run.Observations)
	if err != nil {
		return err
	}
	short, err := json.Marshal(summary)
	if err != nil {
		return err
	}
	full, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `
    INSERT INTO ops_openai_quota_forecast_runs
      (scope_id,policy_id,bucket_at,as_of,generated_at,model_version,observations,summary,detail)
    VALUES ($1,$2,$3,$4,$5,$6,$7::jsonb,$8::jsonb,$9::jsonb)
    ON CONFLICT (scope_id,policy_id,bucket_at) DO NOTHING`,
		run.ScopeID, run.PolicyID, run.BucketAt, run.AsOf, run.GeneratedAt, run.ModelVersion,
		string(observations), string(short), string(full))
	return err
}

func (r *openAIQuotaForecastRepository) LatestRuns(ctx context.Context, scopeID, policyID string, limit int, detail bool) ([]service.QuotaForecastRun, error) {
	if limit <= 0 {
		return nil, errors.New("forecast limit must be positive")
	}
	columns := "summary"
	if detail {
		columns = "summary || detail"
	}
	rows, err := r.db.QueryContext(ctx, `
    SELECT bucket_at,as_of,generated_at,`+columns+`
    FROM ops_openai_quota_forecast_runs
    WHERE scope_id=$1 AND policy_id=$2 AND model_version=$3
    ORDER BY bucket_at DESC LIMIT $4`, scopeID, policyID, service.QuotaForecastModelVersion, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var runs []service.QuotaForecastRun
	for rows.Next() {
		run := service.QuotaForecastRun{ScopeID: scopeID, PolicyID: policyID, ModelVersion: service.QuotaForecastModelVersion}
		var data []byte
		if err := rows.Scan(&run.BucketAt, &run.AsOf, &run.GeneratedAt, &data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &run.Report); err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

func (r *openAIQuotaForecastRepository) History(ctx context.Context, scopeID string, since time.Time) ([]service.QuotaForecastRun, error) {
	// Switching policy can create a second run in a slot. Use the last
	// completed observation for that slot and keep chronological ordering.
	rows, err := r.db.QueryContext(ctx, `
    SELECT DISTINCT ON (bucket_at) policy_id,bucket_at,as_of,generated_at,observations
    FROM ops_openai_quota_forecast_runs
    WHERE scope_id=$1 AND bucket_at >= $2 AND model_version=$3
    ORDER BY bucket_at ASC, generated_at DESC, id DESC`, scopeID, since, service.QuotaForecastModelVersion)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var runs []service.QuotaForecastRun
	for rows.Next() {
		run := service.QuotaForecastRun{ScopeID: scopeID, ModelVersion: service.QuotaForecastModelVersion}
		var data []byte
		if err := rows.Scan(&run.PolicyID, &run.BucketAt, &run.AsOf, &run.GeneratedAt, &data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(data, &run.Observations); err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}
