-- OpenAI quota forecast diagnostics. All statements are read-only SELECTs.
-- Run against the affected deployment using an existing database client.
-- Results contain account/group IDs, quota numbers and timestamps only.
-- No credentials, email addresses, proxy data or request contents are returned.
-- This does not refresh upstream quota, consume credits or change settings.

-- 1. Check whether the task runs and when it last completed.
SELECT CURRENT_TIMESTAMP AS checked_at,
       job_name, last_run_at, last_success_at, last_error_at,
       last_error, last_duration_ms, last_result
FROM ops_job_heartbeats
WHERE job_name = 'openai_quota_forecast';

-- 2. Inspect recent completed batches for the CURRENT scope and policy.
WITH cfg AS (
    SELECT value::jsonb AS v
    FROM settings WHERE key = 'ops_openai_quota_forecast_v1'
)
SELECT cfg.v->>'mode' AS mode,
       cfg.v->>'plan_key' AS plan_key, cfg.v->>'group_id' AS group_id,
       r.bucket_at, r.generated_at, r.summary->>'state' AS state,
       r.summary->'quality' AS quality,
       r.summary->'decision'->'reason_codes' AS reason_codes
FROM cfg
LEFT JOIN ops_openai_quota_forecast_runs r
  ON r.scope_id = (cfg.v->>'scope_id')::uuid
 AND r.policy_id = (cfg.v->>'policy_id')::uuid
 AND r.model_version = 1
ORDER BY r.bucket_at DESC LIMIT 12;

-- 3. Raw quota projection before forecast validation. Compare window minutes,
-- reset seconds and absolute reset with the forecast's invalid/missing label.
-- Include disabled accounts to diagnose the all-groups intersection problem.
WITH cfg AS (
    SELECT value::jsonb AS v
    FROM settings WHERE key = 'ops_openai_quota_forecast_v1'
), candidates AS (
    SELECT a.*, regexp_replace(lower(COALESCE(a.credentials->>'plan_type', '')),
                              '[[:space:]_-]+', '', 'g') AS plan_key
    FROM accounts a
    WHERE a.platform = 'openai' AND a.type = 'oauth'
      AND a.deleted_at IS NULL AND a.parent_account_id IS NULL
      AND COALESCE(NULLIF(btrim(a.quota_dimension), ''), 'global') = 'global'
)
SELECT a.id, a.status, a.schedulable,
       ARRAY(SELECT ag.group_id FROM account_groups ag
             WHERE ag.account_id = a.id ORDER BY ag.group_id) AS group_ids,
       jsonb_build_object(
           'observed_at', a.extra->'codex_usage_updated_at',
           'used_5h', a.extra->'codex_5h_used_percent',
           'minutes_5h', a.extra->'codex_5h_window_minutes',
           'reset_seconds_5h', a.extra->'codex_5h_reset_after_seconds',
           'reset_at_5h', a.extra->'codex_5h_reset_at',
           'used_7d', a.extra->'codex_7d_used_percent',
           'minutes_7d', a.extra->'codex_7d_window_minutes',
           'reset_seconds_7d', a.extra->'codex_7d_reset_after_seconds',
           'reset_at_7d', a.extra->'codex_7d_reset_at'
       ) AS quota
FROM candidates a CROSS JOIN cfg
WHERE (CASE WHEN a.plan_key = 'chatgptpro' THEN 'pro' ELSE a.plan_key END) = cfg.v->>'plan_key'
  AND (cfg.v->>'group_id' IS NULL OR EXISTS (
      SELECT 1 FROM account_groups ag
      WHERE ag.account_id = a.id AND ag.group_id = (cfg.v->>'group_id')::bigint
  ))
ORDER BY a.id;

-- 4. Per-account evidence over 26h. Repeated observations, large gaps,
-- moving reset times and usage decreases explain rejected trend segments.
-- These are diagnostic counts, not a replacement for the engine's hourly
-- coverage calculation. Policy changes share observations within one scope.
WITH cfg AS (
    SELECT value::jsonb AS v
    FROM settings WHERE key = 'ops_openai_quota_forecast_v1'
), batches AS (
    SELECT DISTINCT ON (r.bucket_at) r.bucket_at, r.observations
    FROM ops_openai_quota_forecast_runs r CROSS JOIN cfg
    WHERE r.scope_id = (cfg.v->>'scope_id')::uuid
      AND r.model_version = 1
      AND r.bucket_at >= CURRENT_TIMESTAMP - INTERVAL '26 hours'
    ORDER BY r.bucket_at, r.generated_at DESC, r.id DESC
), samples AS (
    SELECT b.bucket_at, (o->>'account_id')::bigint AS account_id,
           o->>'status' AS status,
           (o->'seven_day'->>'observed_at')::timestamptz AS observed_at,
           (o->'seven_day'->>'reset_at')::timestamptz AS reset_at,
           (o->'seven_day'->>'used_pp')::double precision AS used_pp,
           COALESCE(o->'seven_day'->>'issue', '') AS issue_7d,
           COALESCE(o->'five_hour'->>'issue', '') AS issue_5h
    FROM batches b CROSS JOIN LATERAL jsonb_array_elements(b.observations) AS o
), pairs AS (
    SELECT *,
           lag(bucket_at) OVER w AS prev_bucket,
           lag(observed_at) OVER w AS prev_observed,
           lag(reset_at) OVER w AS prev_reset,
           lag(used_pp) OVER w AS prev_used,
           lag(issue_7d) OVER w AS prev_issue
    FROM samples
    WINDOW w AS (PARTITION BY account_id ORDER BY bucket_at)
)
SELECT account_id,
       (array_agg(status ORDER BY bucket_at DESC))[1] AS latest_status,
       count(*) AS sample_count,
       min(bucket_at) AS first_batch, max(bucket_at) AS last_batch,
       max(observed_at) AS last_confirmed_7d,
       count(*) FILTER (WHERE issue_5h = 'invalid') AS invalid_5h_samples,
       count(*) FILTER (WHERE issue_7d <> '') AS unusable_7d_samples,
       count(*) FILTER (WHERE bucket_at - prev_bucket > INTERVAL '15 minutes') AS missing_batch_intervals,
       count(*) FILTER (WHERE observed_at = prev_observed) AS repeated_7d_observations,
       count(*) FILTER (WHERE observed_at - prev_observed > INTERVAL '2 hours') AS observation_gaps_over_2h,
       count(*) FILTER (WHERE abs(extract(epoch FROM reset_at - prev_reset)) > 300) AS reset_shifts_over_5m,
       count(*) FILTER (WHERE used_pp < prev_used) AS usage_decreases,
       count(*) FILTER (
           WHERE issue_7d = '' AND prev_issue = ''
             AND observed_at > prev_observed
             AND observed_at - prev_observed <= INTERVAL '2 hours'
             AND abs(extract(epoch FROM reset_at - prev_reset)) <= 300
             AND observed_at < prev_reset AND used_pp >= prev_used
       ) AS candidate_trend_pairs
FROM pairs GROUP BY account_id ORDER BY account_id;
