package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

type forecastJSONColumn string

func (kind forecastJSONColumn) Match(v driver.Value) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	if kind == "observations" {
		var obs []service.QuotaForecastObservation
		return json.Unmarshal([]byte(s), &obs) == nil && len(obs) == 1 && obs[0].AccountID == 18
	}
	var m map[string]json.RawMessage
	if json.Unmarshal([]byte(s), &m) != nil {
		return false
	}
	if kind == "summary" {
		return string(m["state"]) == "\"ready\"" && m["accounts"] == nil && m["timeline"] == nil && m["gaps"] == nil
	}
	return m["accounts"] != nil && m["timeline"] != nil && m["gaps"] != nil && m["state"] == nil
}

func forecastRepositoryRun() service.QuotaForecastRun {
	now := time.Date(2026, 12, 25, 3, 0, 0, 0, time.UTC)
	report := &service.QuotaForecastReport{
		ScopeID: uuid.NewString(), PolicyID: uuid.NewString(), State: "ready",
		BucketAt: now, AsOf: now, GeneratedAt: now.Add(time.Second),
		Timeline: []service.QuotaForecastHour{{StartAt: now}},
		Accounts: []service.QuotaForecastAccount{{AccountID: 18}},
	}
	return service.QuotaForecastRun{
		ScopeID: report.ScopeID, PolicyID: report.PolicyID,
		BucketAt: now, AsOf: now, GeneratedAt: report.GeneratedAt,
		ModelVersion: service.QuotaForecastModelVersion,
		Report:       report, Observations: []service.QuotaForecastObservation{{AccountID: 18}},
	}
}

func TestOpenAIQuotaForecastRepositorySaveAtomic(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	repo := NewOpenAIQuotaForecastRepository(db)
	run := forecastRepositoryRun()
	for _, count := range []int64{1, 0} {
		mock.ExpectExec(`INSERT INTO ops_openai_quota_forecast_runs .* ON CONFLICT \(scope_id,policy_id,bucket_at\) DO NOTHING`).
			WithArgs(run.ScopeID, run.PolicyID, run.BucketAt, run.AsOf, run.GeneratedAt, run.ModelVersion,
				forecastJSONColumn("observations"), forecastJSONColumn("summary"), forecastJSONColumn("detail")).
			WillReturnResult(sqlmock.NewResult(0, count))
		require.NoError(t, repo.SaveRun(context.Background(), &run))
	}
	require.Len(t, run.Report.Accounts, 1)
	run.Observations = nil
	require.Error(t, repo.SaveRun(context.Background(), &run))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestOpenAIQuotaForecastRepositoryReads(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	repo := NewOpenAIQuotaForecastRepository(db)
	run := forecastRepositoryRun()
	ctx := context.Background()
	for _, detail := range []bool{false, true} {
		column := "summary"
		body := `{"state":"ready"}`
		if detail {
			column = `summary \|\| detail`
			body = `{"state":"ready","accounts":[{"account_id":18}]}`
		}
		mock.ExpectQuery(`SELECT bucket_at,as_of,generated_at,`+column+` FROM ops_openai_quota_forecast_runs WHERE scope_id=\$1 AND policy_id=\$2 AND model_version=\$3 ORDER BY bucket_at DESC LIMIT \$4`).
			WithArgs(run.ScopeID, run.PolicyID, run.ModelVersion, 4).
			WillReturnRows(sqlmock.NewRows([]string{"bucket_at", "as_of", "generated_at", "report"}).
				AddRow(run.BucketAt, run.AsOf, run.GeneratedAt, body)).RowsWillBeClosed()
		items, err := repo.LatestRuns(ctx, run.ScopeID, run.PolicyID, 4, detail)
		require.NoError(t, err)
		require.Len(t, items, 1)
		require.Nil(t, items[0].Observations)
		require.Equal(t, "ready", items[0].Report.State)
		require.Equal(t, detail, len(items[0].Report.Accounts) == 1)
	}
	pattern := `SELECT DISTINCT ON \(bucket_at\) policy_id,bucket_at,as_of,generated_at,observations FROM ops_openai_quota_forecast_runs WHERE scope_id=\$1 AND bucket_at >= \$2 AND model_version=\$3 ORDER BY bucket_at ASC, generated_at DESC, id DESC`
	for _, observations := range []string{`[{"account_id":18}]`, "{"} {
		mock.ExpectQuery(pattern).WithArgs(run.ScopeID, run.BucketAt, run.ModelVersion).
			WillReturnRows(sqlmock.NewRows([]string{"policy_id", "bucket_at", "as_of", "generated_at", "observations"}).
				AddRow(run.PolicyID, run.BucketAt, run.AsOf, run.GeneratedAt, observations)).RowsWillBeClosed()
		history, err := repo.History(ctx, run.ScopeID, run.BucketAt)
		if observations == "{" {
			require.Error(t, err)
			require.Empty(t, history)
			continue
		}
		require.NoError(t, err)
		require.Len(t, history, 1)
		require.Equal(t, run.Observations, history[0].Observations)
		require.Nil(t, history[0].Report)
	}
	require.NoError(t, mock.ExpectationsWereMet())
}

// No application DSN is ever used. DDL and test rows live in a fresh schema
// inside one transaction; rollback removes the schema even on assertion failure.
func TestOpenAIQuotaForecastRepositoryPostgres(t *testing.T) {
	dsn := os.Getenv("OPENAI_QUOTA_FORECAST_TEST_DSN")
	if dsn == "" {
		t.Skip("set OPENAI_QUOTA_FORECAST_TEST_DSN to run the isolated PostgreSQL test")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	name := pq.QuoteIdentifier("forecast_test_" + uuid.NewString())
	_, err = tx.ExecContext(ctx, "CREATE SCHEMA "+name)
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, "SET LOCAL search_path TO "+name)
	require.NoError(t, err)
	migration, err := os.ReadFile(filepath.Join("..", "..", "migrations", "254_openai_quota_forecast.sql"))
	require.NoError(t, err)
	_, err = tx.ExecContext(ctx, string(migration))
	require.NoError(t, err)
	repo := &openAIQuotaForecastRepository{db: tx}
	run := forecastRepositoryRun()
	require.NoError(t, repo.SaveRun(ctx, &run))
	run.Report.State = "empty"
	require.NoError(t, repo.SaveRun(ctx, &run))
	items, err := repo.LatestRuns(ctx, run.ScopeID, run.PolicyID, 2, true)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, "ready", items[0].Report.State)
	require.Equal(t, run.Report.Accounts, items[0].Report.Accounts)
	run.PolicyID = uuid.NewString()
	run.Report.PolicyID = run.PolicyID
	run.GeneratedAt = run.GeneratedAt.Add(time.Second)
	run.Report.GeneratedAt = run.GeneratedAt
	require.NoError(t, repo.SaveRun(ctx, &run))
	history, err := repo.History(ctx, run.ScopeID, run.BucketAt)
	require.NoError(t, err)
	require.Len(t, history, 1)
	require.Equal(t, run.PolicyID, history[0].PolicyID)
}
