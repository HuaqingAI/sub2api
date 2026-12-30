package service

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func diagnosticTestRun(cfg QuotaForecastSettings, at time.Time, accounts ...Account) QuotaForecastRun {
	return QuotaForecastRun{
		ScopeID: cfg.ScopeID, PolicyID: cfg.PolicyID, ModelVersion: QuotaForecastModelVersion,
		BucketAt: at.Truncate(quotaForecastInterval), AsOf: at, GeneratedAt: at,
		Observations: BuildQuotaForecastObservations(accounts, cfg, nil, OpsOpenAIAccountQuotaAutoPauseSettings{}, at, nil),
	}
}

func TestQuotaForecastDiagnosticsShortWindowNotProvided(t *testing.T) {
	now, cfg := quotaForecastExample()
	cfg.ScopeID, cfg.PolicyID = "pool", "policy"
	at := now.Add(-quotaForecastInterval)
	older := diagnosticTestRun(cfg, at, forecastZeroShortWindowAccount(1, at))
	// The original model rejected zero minutes before parsing the reset.
	zero := 0.0
	older.Observations[0].FiveHour.Issue = "invalid"
	older.Observations[0].FiveHour.UsedPP = &zero
	a := forecastZeroShortWindowAccount(1, now)
	history := []QuotaForecastRun{older, diagnosticTestRun(cfg, now, a)}
	b := NewQuotaForecastDiagnosticsBuilder(cfg, now, history, nil, OpsOpenAIAccountQuotaAutoPauseSettings{})
	b.Add([]Account{a})
	row := b.Build().Accounts[0]
	require.Equal(t, "not_provided", row.FiveHour.Current.Issue)
	require.Nil(t, row.FiveHour.Current.UsedPP)
	require.Nil(t, row.FiveHour.Current.ResetAt)
	require.Nil(t, row.FiveHour.Current.ResetAfterSeconds)
	require.Equal(t, "0", *row.FiveHour.Raw.WindowMinutes.Value)
	require.Equal(t, "0", *row.FiveHour.Raw.UsedPercent.Value)
	require.Equal(t, "0", *row.FiveHour.Raw.ResetAfterSeconds.Value)
	require.Equal(t, []string{"WINDOW_NOT_PROVIDED", "NO_VALID_SAMPLES"}, row.FiveHour.Codes)
	require.Equal(t, "not_provided", row.Samples[0].FiveHour.Issue)
	require.Equal(t, "invalid", row.Samples[1].FiveHour.Issue)
	require.Zero(t, *row.Samples[1].FiveHour.UsedPP)
	require.Empty(t, row.SevenDay.Current.Issue)
}

func TestQuotaForecastDiagnosticsCompletedSlots(t *testing.T) {
	now, cfg := quotaForecastExample()
	cfg.ScopeID, cfg.PolicyID = "pool", "new"
	start := now.Add(-26 * time.Hour)
	history := make([]QuotaForecastRun, 0, 105)
	for i := 0; i <= 104; i++ {
		at := start.Add(time.Duration(i) * quotaForecastInterval)
		a := forecastSourceAccount(1, at)
		reset := start.Add(168 * time.Hour)
		if i > 24 {
			reset = reset.Add(time.Duration(i-24) * quotaForecastInterval)
		}
		a.Extra["codex_7d_reset_at"] = reset.Format(time.RFC3339)
		a.Extra["codex_7d_reset_after_seconds"] = int(reset.Sub(at).Seconds())
		a.Extra["codex_5h_window_minutes"] = 0
		history = append(history, diagnosticTestRun(cfg, at, a))
	}
	b := NewQuotaForecastDiagnosticsBuilder(cfg, now, history, nil, OpsOpenAIAccountQuotaAutoPauseSettings{})
	b.Add([]Account{forecastSourceAccount(1, now)})
	out := b.Build()
	require.Equal(t, QuotaForecastDiagnosticsHistory{StartAt: start, EndAt: now, ExpectedSlots: 105, RecordedSlots: 105}, out.History)
	require.Len(t, out.Accounts, 1)
	row := out.Accounts[0]
	require.Len(t, row.Samples, 8)
	for i, sample := range row.Samples {
		require.Equal(t, now.Add(-time.Duration(i)*quotaForecastInterval), sample.BucketAt)
	}
	require.Equal(t, QuotaForecastDiagnosticStats{Samples: 105, ValidSamples: 105, ResetShifts: 80, TrendPairs: 104}, row.SevenDay.Stats)
	require.Contains(t, row.SevenDay.Codes, "RESET_SHIFT")
	require.Zero(t, row.FiveHour.Stats.ValidSamples)
	require.Contains(t, row.FiveHour.Codes, "NO_VALID_SAMPLES")
	require.Equal(t, out, b.Build(), "reading the diagnostic cannot count live or historical samples twice")
}

func TestQuotaForecastDiagnosticsSelectsLatestCompletedObservation(t *testing.T) {
	now, cfg := quotaForecastExample()
	cfg.ScopeID, cfg.PolicyID = "pool", "current"
	at := now.Add(-quotaForecastInterval)
	a := forecastSourceAccount(1, at)
	latest := diagnosticTestRun(cfg, at, a)
	latest.PolicyID, latest.GeneratedAt = "prior-policy", at.Add(time.Second)
	wrong := forecastSourceAccount(1, at)
	wrong.Extra["codex_7d_used_percent"] = 99
	earlier := diagnosticTestRun(cfg, at, wrong)
	history := []QuotaForecastRun{latest, earlier,
		diagnosticTestRun(cfg, now.Add(-27*time.Hour), wrong),
		diagnosticTestRun(cfg, now.Add(-time.Hour), forecastSourceAccount(1, now.Add(-time.Hour))),
	}
	for _, mutate := range []func(*QuotaForecastRun){
		func(r *QuotaForecastRun) { r.ScopeID = "other" },
		func(r *QuotaForecastRun) { r.ModelVersion++ },
		func(r *QuotaForecastRun) { r.GeneratedAt = now.Add(time.Second) },
		func(r *QuotaForecastRun) { r.Observations = nil },
		func(r *QuotaForecastRun) { r.GeneratedAt = time.Time{} },
		func(r *QuotaForecastRun) { r.BucketAt = now.Add(-time.Second) },
	} {
		r := diagnosticTestRun(cfg, now, wrong)
		mutate(&r)
		history = append(history, r)
	}
	// An advancing shared timestamp alone must not confirm another weekly read.
	a.Extra["codex_usage_updated_at"] = now.Format(time.RFC3339)
	b := NewQuotaForecastDiagnosticsBuilder(cfg, now, history, nil, OpsOpenAIAccountQuotaAutoPauseSettings{})
	b.Add([]Account{a})
	out := b.Build()
	require.Equal(t, 2, out.History.RecordedSlots)
	require.Equal(t, 103, out.History.MissingSlots)
	row := out.Accounts[0]
	require.Len(t, row.Samples, 2)
	require.Equal(t, 36.0, *row.Samples[0].SevenDay.UsedPP)
	require.Equal(t, now.Format(time.RFC3339), *row.RawUpdatedAt.Value)
	require.Equal(t, at, *row.SevenDay.Current.ObservedAt)
	require.NotContains(t, row.SevenDay.Codes, "UPDATED_AT_INVALID")
}

func TestQuotaForecastDiagnosticsReasonsAndBoundaries(t *testing.T) {
	now, cfg := quotaForecastExample()
	for _, tc := range []struct {
		key   string
		value any
		code  string
	}{
		{"codex_5h_used_percent", 101, "USED_PERCENT_INVALID"},
		{"codex_5h_window_minutes", 120, "WINDOW_MINUTES_INVALID"},
		{"codex_5h_reset_after_seconds", -1, "RESET_AFTER_INVALID"},
		{"codex_5h_reset_after_seconds", 1.5, "RESET_AFTER_INVALID"},
		{"codex_5h_reset_after_seconds", 18301, "RESET_AFTER_INVALID"},
		{"codex_usage_updated_at", "unparseable", "UPDATED_AT_INVALID"},
		{"codex_5h_reset_at", nil, "RESET_AT_MISSING"},
		{"codex_5h_reset_at", now.Format(time.RFC3339), "RESET_TIME_CONFLICT"},
		{"codex_5h_reset_after_seconds", 120, "RESET_TIME_CONFLICT"},
	} {
		a := forecastSourceAccount(1, now)
		a.Extra[tc.key] = tc.value
		b := NewQuotaForecastDiagnosticsBuilder(cfg, now, nil, nil, OpsOpenAIAccountQuotaAutoPauseSettings{})
		b.Add([]Account{a})
		window := b.Build().Accounts[0].FiveHour
		require.NotEmpty(t, window.Current.Issue)
		require.Equal(t, []string{tc.code, "NO_VALID_SAMPLES"}, window.Codes)
	}
	w := func(at, reset time.Time, used float64) QuotaForecastWindow {
		return QuotaForecastWindow{ObservedAt: &at, ResetAt: &reset, UsedPP: &used}
	}
	reset := now.Add(24 * time.Hour)
	samples := []QuotaForecastWindow{
		w(now.Add(-5*time.Hour), reset, 0),
		w(now.Add(-5*time.Hour), reset, 0),
		w(now.Add(-3*time.Hour), reset.Add(5*time.Minute), 2),
		w(now, reset.Add(11*time.Minute), 1),
	}
	window := QuotaForecastDiagnosticWindow{}
	for i, sample := range samples {
		var next QuotaForecastWindow
		if i+1 < len(samples) {
			next = samples[i+1]
		}
		window.Stats.record(sample, next)
	}
	window.historyCodes()
	require.Equal(t, QuotaForecastDiagnosticStats{Samples: 4, ValidSamples: 4, RepeatObserved: 1, GapsOver2h: 1, ResetShifts: 1, UsageDecreases: 1, TrendPairs: 1}, window.Stats)
	require.ElementsMatch(t, []string{"REPEATED_OBSERVATION", "OBSERVATION_GAP", "RESET_SHIFT", "USAGE_DECREASE"}, window.Codes)
}

func TestQuotaForecastDiagnosticsPrivacyAndPoolMembership(t *testing.T) {
	now, cfg := quotaForecastExample()
	group := int64(42)
	cfg.GroupID, cfg.ScopeID, cfg.PolicyID = &group, "pool", "policy"
	a := forecastSourceAccount(1, now)
	a.GroupIDs = []int64{group}
	a.Name = "PRIVATE_NAME"
	a.Credentials["chatgpt_account_id"] = "PRIVATE_ID"
	a.Credentials["chatgpt_user_id"] = "PRIVATE_USER"
	a.Extra["private_field"] = "PRIVATE_EMAIL@example.com"
	a.Extra["codex_5h_window_minutes"] = map[string]any{"private_field": "PRIVATE_OBJECT"}
	a.Extra["codex_5h_reset_at"] = []string{"PRIVATE_ARRAY"}
	a.Extra["codex_5h_reset_after_seconds"] = math.NaN()
	a.Extra["codex_7d_used_percent"] = "PRIVATE_TOKEN"
	a.Extra["codex_7d_window_minutes"] = strings.Repeat("1", 129)
	a.Extra["codex_7d_reset_after_seconds"] = math.Inf(1)
	twin := a
	twin.ID = 2
	other := forecastSourceAccount(3, now)
	shadow := a
	shadow.ID, shadow.ParentAccountID = 4, &a.ID
	otherPlan := forecastSourceAccount(5, now)
	otherPlan.GroupIDs = []int64{group}
	otherPlan.Credentials["plan_type"] = "plus"
	history := diagnosticTestRun(cfg, now, forecastSourceAccount(1, now))
	history.Observations = []QuotaForecastObservation{{AccountID: 1, PlanKey: cfg.PlanKey, Status: "PRIVATE_STATUS", SevenDay: QuotaForecastWindow{Issue: "PRIVATE_ISSUE"}}}
	b := NewQuotaForecastDiagnosticsBuilder(cfg, now, []QuotaForecastRun{history}, nil, OpsOpenAIAccountQuotaAutoPauseSettings{})
	b.Add([]Account{a, other, shadow})
	b.Add([]Account{otherPlan, a, twin})
	out := b.Build()
	require.Len(t, out.Accounts, 2)
	row := out.Accounts[0]
	require.Equal(t, "duplicate", row.Status)
	require.Equal(t, "duplicate", out.Accounts[1].Status)
	require.Equal(t, QuotaForecastDiagnosticScalar{Type: "object"}, row.FiveHour.Raw.WindowMinutes)
	require.Equal(t, QuotaForecastDiagnosticScalar{Type: "array"}, row.FiveHour.Raw.ResetAt)
	require.Nil(t, row.FiveHour.Raw.ResetAfterSeconds.Value)
	require.Nil(t, row.SevenDay.Raw.ResetAfterSeconds.Value)
	require.Nil(t, row.SevenDay.Raw.WindowMinutes.Value)
	require.Equal(t, "0", *row.FiveHour.Raw.UsedPercent.Value)
	require.Equal(t, "unknown", row.Samples[0].Status)
	require.Equal(t, "invalid", row.Samples[0].SevenDay.Issue)
	data, err := json.Marshal(out)
	require.NoError(t, err)
	for _, secret := range []string{"PRIVATE_", "private_field", "secretToken", "access_token", "credentials", "chatgpt_", "extra"} {
		require.NotContains(t, string(data), secret)
	}
}
