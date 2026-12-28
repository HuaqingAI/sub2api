package service

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func quotaForecastExample() (time.Time, QuotaForecastSettings) {
	return time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC), QuotaForecastSettings{
		Mode: "observe", PlanKey: "pro", LeadHours: 6, SafetyPercent: 20, NewAccountLimitPP: 100,
	}
}

func forecastSourceAccount(id int64, now time.Time) Account {
	return Account{
		ID: id, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true,
		Credentials: map[string]any{"plan_type": " ChatGPT_Pro ", "access_token": "secretToken"},
		Extra: map[string]any{
			"codex_usage_updated_at":       now.Format(time.RFC3339),
			"codex_7d_used_percent":        36,
			"codex_7d_reset_after_seconds": 63 * 3600,
			"codex_7d_reset_at":            now.Add(63 * time.Hour).Format(time.RFC3339),
			"codex_5h_used_percent":        0,
			"codex_5h_reset_at":            now.Add(time.Hour).Format(time.RFC3339),
		},
	}
}

func TestQuotaForecastBudgetAndLimits(t *testing.T) {
	now, cfg := quotaForecastExample()
	a := forecastSourceAccount(1, now)
	for _, tc := range []struct {
		threshold         int
		remaining, budget float64
	}{{100, 64, 24.38}, {90, 54, 20.57}} {
		obs := BuildQuotaForecastObservations([]Account{a}, cfg, map[string]int{PlatformOpenAI: tc.threshold}, OpsOpenAIAccountQuotaAutoPauseSettings{}, now, nil)
		r := BuildQuotaForecast(cfg, now, nil, obs, nil)
		require.Equal(t, "warming_up", r.State)
		require.Nil(t, r.Decision.RecommendedAccounts)
		require.Equal(t, tc.remaining, r.Supply.AvailablePP)
		require.Equal(t, float64(tc.threshold), r.Supply.NewAccountLimitPP)
		require.InDelta(t, tc.budget, *r.Accounts[0].DailyBudgetPP, 0.01)
		require.True(t, obs[0].FiveHour.valid(), "a real zero is valid")
	}
	a.Credentials[accountSchedulingThresholdCredentialKey] = 95
	a.Extra["auto_pause_7d_disabled"] = true
	a.Extra[OpenAIAutoResetCreditEnabledExtraKey] = true
	a.Extra[OpenAIAutoResetCredit7dThresholdExtraKey] = 0.925
	o := BuildQuotaForecastObservations([]Account{a}, cfg, map[string]int{PlatformOpenAI: 90}, OpsOpenAIAccountQuotaAutoPauseSettings{DefaultThreshold5h: .7, DefaultThreshold7d: .8}, now, nil)[0]
	require.Equal(t, 70.0, o.FiveHour.LimitPP)
	require.Equal(t, 92.5, o.SevenDay.LimitPP)
	require.Equal(t, 80.0, o.GlobalLimitPP)
}

func TestQuotaForecastScopedPagesAndIdentity(t *testing.T) {
	now, cfg := quotaForecastExample()
	a := forecastSourceAccount(1, now)
	a.GroupIDs = []int64{4, 5}
	a.Credentials["chatgpt_account_id"] = "testWorkspace"
	a.Credentials["chatgpt_user_id"] = "testMember"
	shadow := forecastSourceAccount(2, now)
	shadow.ParentAccountID = &a.ID
	other := forecastSourceAccount(3, now)
	other.Credentials["plan_type"] = "promax"
	c := NewQuotaForecastCollector(cfg, nil, OpsOpenAIAccountQuotaAutoPauseSettings{}, now, nil)
	c.Add([]Account{a, shadow, other, a})
	unknown := forecastSourceAccount(5, now)
	delete(unknown.Credentials, "plan_type")
	c.Add([]Account{unknown, unknown})
	require.Equal(t, 1, c.UnknownPlanCount())
	require.Len(t, c.Observations(), 1)
	require.True(t, c.Observations()[0].Shared)
	twin := a
	twin.ID = 4
	twin.GroupIDs = []int64{6}
	c.Add([]Account{twin})
	obs := c.Observations()
	require.Len(t, obs, 2)
	require.Equal(t, "duplicate", obs[0].Status)
	require.Equal(t, "duplicate", obs[1].Status)
	require.False(t, obs[0].NoCommonGroup)
	r := BuildQuotaForecast(cfg, now, nil, obs, nil)
	require.Equal(t, "insufficient", r.State)
	require.Contains(t, r.Decision.ReasonCodes, "IDENTITY_CONFLICT")
	require.NotContains(t, r.Decision.ReasonCodes, "NO_COMMON_GROUP")
	data, err := json.Marshal(obs)
	require.NoError(t, err)
	for _, s := range []string{"testWorkspace", "testMember", "secretToken", "credentials", "extra"} {
		require.NotContains(t, string(data), s)
	}
	cfg.GroupID = &a.GroupIDs[0]
	require.Len(t, BuildQuotaForecastObservations([]Account{a, twin}, cfg, nil, OpsOpenAIAccountQuotaAutoPauseSettings{}, now, nil), 1)
}

func TestQuotaForecastGroupIntersectionUsesServingAccounts(t *testing.T) {
	now, cfg := quotaForecastExample()
	var pool []Account
	for id := int64(1); id <= 14; id++ {
		a := forecastSourceAccount(id, now)
		a.GroupIDs = []int64{4, 100 + id}
		pool = append(pool, a)
	}
	for _, tc := range []struct {
		name     string
		groups   []int64
		disable  bool
		resume   time.Duration
		expire   time.Duration
		status   string
		disjoint bool
	}{
		{name: "disabled ungrouped", disable: true, status: "disabled"},
		{name: "expired other group", groups: []int64{5}, expire: -time.Hour, status: "expired"},
		{name: "active other group", groups: []int64{5}, status: "active", disjoint: true},
		{name: "active ungrouped", status: "active", disjoint: true},
		{name: "recovers before expiry", groups: []int64{5}, resume: time.Hour, expire: 2 * time.Hour, status: "blocked", disjoint: true},
		{name: "recovers without expiry", groups: []int64{5}, resume: time.Hour, status: "blocked", disjoint: true},
		{name: "expires during block", groups: []int64{5}, resume: 2 * time.Hour, expire: time.Hour, status: "blocked"},
		{name: "expires on recovery", groups: []int64{5}, resume: time.Hour, expire: time.Hour, status: "blocked"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			other := forecastSourceAccount(15, now)
			other.GroupIDs = tc.groups
			other.Schedulable = !tc.disable
			if tc.resume != 0 {
				other.RateLimitResetAt = forecastUTC(now.Add(tc.resume))
			}
			if tc.expire != 0 {
				other.AutoPauseOnExpired = true
				other.ExpiresAt = forecastUTC(now.Add(tc.expire))
			}
			c := NewQuotaForecastCollector(cfg, nil, OpsOpenAIAccountQuotaAutoPauseSettings{}, now, nil)
			c.Add([]Account{other})
			c.Add(pool)
			obs := c.Observations()
			require.Len(t, obs, 15)
			require.Equal(t, tc.status, obs[0].Status)
			r := BuildQuotaForecast(cfg, now, nil, obs, nil)
			require.Len(t, r.Accounts, 15)
			if tc.disjoint {
				require.Contains(t, r.Decision.ReasonCodes, "NO_COMMON_GROUP")
				require.Equal(t, "insufficient", r.State)
			} else {
				require.NotContains(t, r.Decision.ReasonCodes, "NO_COMMON_GROUP")
				require.Equal(t, "warming_up", r.State)
				require.Equal(t, 14, r.Supply.AvailableCount)
				require.Equal(t, 14*64.0, r.Supply.AvailablePP)
				require.Zero(t, r.Supply.PendingPP)
			}
		})
	}
}

func TestQuotaForecastNoServingGroupDoesNotImplySupply(t *testing.T) {
	now, cfg := quotaForecastExample()
	a, b := forecastSourceAccount(1, now), forecastSourceAccount(2, now)
	a.GroupIDs, b.GroupIDs = []int64{4}, []int64{5}
	a.Schedulable, b.Schedulable = false, false
	obs := BuildQuotaForecastObservations([]Account{a, b}, cfg, nil, OpsOpenAIAccountQuotaAutoPauseSettings{}, now, nil)
	r := BuildQuotaForecast(cfg, now, nil, obs, nil)
	require.Len(t, r.Accounts, 2)
	require.NotContains(t, r.Decision.ReasonCodes, "NO_COMMON_GROUP")
	require.Contains(t, r.Decision.ReasonCodes, "NO_SUPPLY")
	require.True(t, r.Supply.NoSupply)
	require.Zero(t, r.Supply.AvailablePP)
	require.Nil(t, r.Decision.RecommendedAccounts)
}

func TestQuotaForecastWindowEvidence(t *testing.T) {
	now, cfg := quotaForecastExample()
	a := forecastSourceAccount(1, now)
	read := func(at time.Time, prev []QuotaForecastObservation) []QuotaForecastObservation {
		return BuildQuotaForecastObservations([]Account{a}, cfg, nil, OpsOpenAIAccountQuotaAutoPauseSettings{}, at, prev)
	}
	prev := read(now, nil)
	var history []QuotaForecastRun
	for i := 0; i < 8; i++ {
		at := now.Add(time.Duration(i) * quotaForecastInterval)
		history = append(history, QuotaForecastRun{AsOf: at, Observations: prev})
		a.Extra["codex_usage_updated_at"] = at.Add(quotaForecastInterval).Format(time.RFC3339)
		a.Extra["codex_5h_used_percent"] = i + 1
		prev = read(at.Add(quotaForecastInterval), prev)
		require.Equal(t, now, *prev[0].SevenDay.ObservedAt)
		require.Equal(t, now, *prev[0].SevenDay.FirstSeenAt)
	}
	r := BuildQuotaForecast(cfg, now.Add(2*time.Hour), history, prev, nil)
	require.Zero(t, r.Quality.ValidHours6)
	require.Zero(t, *r.Quality.Coverage24h)
	// A decreased relative countdown matching the same reset proves a real zero delta.
	a.Extra["codex_7d_reset_after_seconds"] = 61 * 3600
	fresh := read(now.Add(2*time.Hour), prev)
	require.True(t, fresh[0].SevenDay.valid())
	require.Equal(t, now.Add(2*time.Hour), *fresh[0].SevenDay.ObservedAt)
	r = BuildQuotaForecast(cfg, now.Add(2*time.Hour), history, fresh, nil)
	require.Equal(t, 2, r.Quality.ValidHours6)
	a.Extra["codex_7d_used_percent"] = 42
	bad := read(now.Add(2*time.Hour), fresh)
	require.Equal(t, "window_conflict", bad[0].SevenDay.Issue)
	a.Extra["codex_usage_updated_at"] = now.Format(time.RFC3339)
	rollback := read(now.Add(2*time.Hour), fresh)
	require.Equal(t, 36.0, *rollback[0].SevenDay.UsedPP)
	require.Equal(t, *fresh[0].SevenDay.ObservedAt, *rollback[0].SevenDay.ObservedAt)
	delete(a.Extra, "codex_7d_used_percent")
	missing := read(now.Add(2*time.Hour), fresh)
	require.Nil(t, missing[0].SevenDay.UsedPP)
	require.Equal(t, "missing", missing[0].SevenDay.Issue)
}

func TestQuotaForecastWindowRejectsBadData(t *testing.T) {
	now, cfg := quotaForecastExample()
	for _, tc := range []struct {
		key   string
		value any
		issue string
	}{
		{"codex_usage_updated_at", "bad", "invalid"},
		{"codex_usage_updated_at", now.Add(time.Minute).Format(time.RFC3339), "future"},
		{"codex_usage_updated_at", now.Add(3 * time.Minute).Format(time.RFC3339), "invalid"},
		{"codex_7d_used_percent", math.NaN(), "invalid"},
		{"codex_7d_used_percent", -1.0, "invalid"},
		{"codex_7d_used_percent", 101.0, "invalid"},
		{"codex_7d_window_minutes", 300, "invalid"},
		{"codex_7d_reset_after_seconds", 1, "window_conflict"},
		{"codex_7d_reset_at", now.Add(172 * time.Hour).Format(time.RFC3339), "invalid"},
	} {
		a := forecastSourceAccount(1, now)
		a.Extra[tc.key] = tc.value
		rows := BuildQuotaForecastObservations([]Account{a}, cfg, nil, OpsOpenAIAccountQuotaAutoPauseSettings{}, now, nil)
		require.Equal(t, tc.issue, rows[0].SevenDay.Issue)
		require.False(t, rows[0].SevenDay.valid())
		_, err := json.Marshal(rows)
		require.NoError(t, err)
	}
	a := forecastSourceAccount(1, now)
	read := func(t time.Time) QuotaForecastObservation {
		return BuildQuotaForecastObservations([]Account{a}, cfg, nil, OpsOpenAIAccountQuotaAutoPauseSettings{}, t, nil)[0]
	}
	require.Equal(t, "stale", read(now.Add(3*time.Hour)).SevenDay.Issue)
	require.Equal(t, "pending_reset", read(now.Add(63*time.Hour)).SevenDay.Issue)
	a.Extra["codex_5h_used_percent"] = 100
	a.TempUnschedulableUntil = forecastUTC(now.Add(2 * time.Hour))
	a.OverloadUntil = forecastUTC(now.Add(3 * time.Hour))
	a.Credentials["subscription_expires_at"] = now.Add(4 * time.Hour).Format(time.RFC3339)
	a.ExpiresAt = forecastUTC(now.Add(2 * time.Hour))
	o := read(now)
	require.Equal(t, "blocked", o.Status)
	require.Equal(t, now.Add(3*time.Hour), *o.ResumeAt)
	require.Equal(t, now.Add(4*time.Hour), *o.EndAt)
	a.AutoPauseOnExpired = true
	require.Equal(t, *a.ExpiresAt, *read(now).EndAt)
}
