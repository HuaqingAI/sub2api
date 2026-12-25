-- A single committed row represents a complete observation/forecast batch.
CREATE TABLE IF NOT EXISTS ops_openai_quota_forecast_runs (
    id BIGSERIAL PRIMARY KEY,
    scope_id UUID NOT NULL,
    policy_id UUID NOT NULL,
    bucket_at TIMESTAMPTZ NOT NULL,
    as_of TIMESTAMPTZ NOT NULL,
    generated_at TIMESTAMPTZ NOT NULL,
    model_version SMALLINT NOT NULL,
    observations JSONB NOT NULL CHECK (jsonb_typeof(observations) = 'array'),
    summary JSONB NOT NULL CHECK (jsonb_typeof(summary) = 'object'),
    detail JSONB NOT NULL CHECK (jsonb_typeof(detail) = 'object'),
    UNIQUE (scope_id, policy_id, bucket_at)
);

CREATE INDEX IF NOT EXISTS idx_ops_openai_quota_forecast_history
    ON ops_openai_quota_forecast_runs (scope_id, bucket_at DESC);
