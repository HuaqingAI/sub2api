package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Synthetic examples of why complete weekly balances and continuous polling
// need not yield a usable consumption rate. They do not identify an upstream cause.
func TestQuotaForecastWeeklyCoverageAcrossQuarterHours(t *testing.T) {
	now, cfg := quotaForecastExample()
	start := now.Add(-24 * time.Hour)
	for _, tc := range []struct {
		name            string
		sliding, jitter bool
		coverage        float64
		hours24, hours6 int
	}{
		{"fixed reset with decreasing countdown", false, false, 1, 24, 6},
		{"alternating job delay", false, true, 1, 24, 6},
		{"ten sliding resets", true, false, (14*4 + 4*20) / (14.0 * 24), 4, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			history := make([]QuotaForecastRun, 0, 96)
			var obs []QuotaForecastObservation
			for slot := 0; slot <= 96; slot++ {
				bucket := start.Add(time.Duration(slot) * quotaForecastInterval)
				asOf := bucket
				if tc.jitter && slot%2 == 1 {
					// Adjacent AsOf values can be 15m30s apart without skipping a bucket.
					asOf = asOf.Add(30 * time.Second)
				}
				accounts := make([]Account, 15)
				for i := range accounts {
					a := forecastSourceAccount(int64(i+1), bucket)
					a.Schedulable = i < 14
					reset := start.Add(7 * 24 * time.Hour)
					if tc.sliding && i < 10 && slot > 16 {
						// After four hours the countdown stops decreasing. The
						// absolute reset now moves by 15m on every observation.
						reset = reset.Add(time.Duration(slot-16) * quotaForecastInterval)
					}
					used := 0
					if i == 10 || i == 11 {
						used = 1
					}
					a.Extra["codex_7d_used_percent"] = used
					a.Extra["codex_7d_window_minutes"] = 10080
					a.Extra["codex_7d_reset_at"] = reset.Format(time.RFC3339)
					a.Extra["codex_7d_reset_after_seconds"] = int(reset.Sub(bucket).Seconds())
					accounts[i] = a
				}
				obs = BuildQuotaForecastObservations(accounts, cfg, nil, OpsOpenAIAccountQuotaAutoPauseSettings{}, asOf, obs)
				if slot < 96 {
					history = append(history, QuotaForecastRun{BucketAt: bucket, AsOf: asOf, Observations: obs})
				}
			}

			r := BuildQuotaForecast(cfg, now, history, obs, time.UTC)
			require.Equal(t, 15, r.Scope.AccountCount)
			require.Equal(t, 14, r.Supply.AvailableCount)
			require.Equal(t, 1398.0, r.Supply.AvailablePP)
			require.Zero(t, r.Quality.UnknownCount)
			require.Zero(t, r.Quality.StaleCount)
			require.NotNil(t, r.Quality.SnapshotCoverage)
			require.Equal(t, 1.0, *r.Quality.SnapshotCoverage)
			require.NotNil(t, r.Quality.Coverage24h)
			require.InDelta(t, tc.coverage, *r.Quality.Coverage24h, forecastEpsilon)
			require.Equal(t, tc.hours24, r.Quality.ValidHours24)
			require.Equal(t, tc.hours6, r.Quality.ValidHours6)
			require.Nil(t, r.Decision.RecommendedAccounts)
			if tc.sliding {
				require.Nil(t, r.DemandPPPerHour.H24)
				require.Nil(t, r.DemandPPPerHour.H6)
				require.Contains(t, r.Decision.ReasonCodes, "NO_HISTORY")
			} else {
				require.NotNil(t, r.DemandPPPerHour.H24)
				require.Zero(t, *r.DemandPPPerHour.H24)
				require.Contains(t, r.Decision.ReasonCodes, "NO_INCREMENT")
			}
		})
	}
}
