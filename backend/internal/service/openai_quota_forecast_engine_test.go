package service

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Each member consumes rate pp/h. Sparse/partial runs are created by changing
// specific rows or slots in the test, without querying the service layer.
func forecastFixture(now time.Time, n, hours int, rate float64) ([]QuotaForecastRun, []QuotaForecastObservation) {
	history := make([]QuotaForecastRun, 0, hours*4)
	for slot := hours * 4; slot >= 0; slot-- {
		at := now.Add(-time.Duration(slot) * quotaForecastInterval)
		obs := make([]QuotaForecastObservation, n)
		for i := range obs {
			reset := now.Add(time.Duration(12*(i%2+1)) * time.Hour)
			for reset.Sub(at) > 168*time.Hour {
				reset = reset.Add(-168 * time.Hour)
			}
			used := 95 - rate*now.Sub(at).Hours()
			if used < 0 {
				used = 0
			}
			obs[i] = QuotaForecastObservation{
				AccountID: int64(i + 1), PlanKey: "pro", Status: "active", ObservedAt: &at, GlobalLimitPP: 100,
				SevenDay: QuotaForecastWindow{ObservedAt: &at, UsedPP: &used, LimitPP: 100, ResetAt: &reset},
			}
		}
		if slot == 0 {
			return history, obs
		}
		history = append(history, QuotaForecastRun{BucketAt: at, AsOf: at, Observations: obs})
	}
	panic("invalid hours")
}

func TestQuotaForecastPurchaseAndLateDelivery(t *testing.T) {
	now, cfg := quotaForecastExample()
	history, obs := forecastFixture(now, 2, 24, .5)
	r := BuildQuotaForecast(cfg, now, history, obs, time.UTC)
	require.Equal(t, "ready", r.State)
	require.Equal(t, 24, r.Quality.ValidHours24)
	require.Equal(t, 1.0, *r.Quality.Coverage24h)
	require.Equal(t, 1.0, *r.DemandPPPerHour.H24)
	require.Nil(t, r.DemandPPPerHour.H72)
	require.Equal(t, "buy", r.Decision.Action)
	require.Equal(t, 1, *r.Decision.RecommendedAccounts)
	require.Equal(t, now.Add(10*time.Hour), *r.Base.FirstGapAt)
	require.Equal(t, now.Add(8*time.Hour+20*time.Minute), *r.Buffered.FirstGapAt)
	require.Equal(t, now.Add(2*time.Hour+20*time.Minute), *r.Decision.OrderBy)
	require.Equal(t, 2.0, r.Base.UnservedPP)
	require.InDelta(t, 4.4, r.Buffered.UnservedPP, forecastEpsilon)
	require.Len(t, r.Timeline, 168)
	require.Equal(t, 1, r.Timeline[12].ResetCount)
	require.Equal(t, 2, r.Supply.Resets24h)
	require.Equal(t, "early_limit", r.Accounts[0].Outlook)
	require.Equal(t, now.Add(10*time.Hour), *r.Accounts[0].EstimatedLimitAt)
	require.Zero(t, r.Decision.PreArrivalGapPP)
	cfg.LeadHours = 14
	r = BuildQuotaForecast(cfg, now, history, obs, nil)
	require.Equal(t, "urgent", r.Decision.Action)
	require.Equal(t, 0, *r.Decision.RecommendedAccounts)
	require.InDelta(t, 4.4, r.Decision.PreArrivalGapPP, forecastEpsilon)
	require.Equal(t, "pre_arrival", r.Gaps[len(r.Gaps)-1].Scenario)
	cfg.LeadHours = 9.5
	cfg.NewAccountLimitPP = 1
	r = BuildQuotaForecast(cfg, now, history, obs, nil)
	require.InDelta(t, 1.4, r.Decision.PreArrivalGapPP, forecastEpsilon)
	require.Equal(t, 3, *r.Decision.RecommendedAccounts)
}

func TestQuotaForecastColdStartAndMissingSlots(t *testing.T) {
	now, cfg := quotaForecastExample()
	r := BuildQuotaForecast(cfg, now, nil, nil, nil)
	require.Equal(t, "empty", r.State)
	require.Nil(t, r.Decision.RecommendedAccounts)
	history, obs := forecastFixture(now, 2, 24, 0)
	r = BuildQuotaForecast(cfg, now, history, obs, nil)
	require.Equal(t, "insufficient", r.State)
	require.Contains(t, r.Decision.ReasonCodes, "NO_INCREMENT")
	require.Nil(t, r.Decision.RecommendedAccounts)
	history, obs = forecastFixture(now, 2, 24, .25)
	r = BuildQuotaForecast(cfg, now, history[72:], obs, nil)
	require.Equal(t, "warming_up", r.State)
	require.Equal(t, .5, *r.DemandPPPerHour.H6)
	require.Nil(t, r.Decision.RecommendedAccounts)
	require.Len(t, r.Timeline, 168)
	for _, h := range r.Timeline {
		require.InDelta(t, .5, h.BaseDemandPP, forecastEpsilon)
	}
	r = BuildQuotaForecast(cfg, now, history[:80], obs, nil)
	require.Equal(t, "insufficient", r.State)
	require.Nil(t, r.DemandPPPerHour.H6)
	require.Nil(t, r.Decision.RecommendedAccounts)
	for i := range obs {
		obs[i].Status = "expired"
	}
	r = BuildQuotaForecast(cfg, now, history, obs, nil)
	require.True(t, r.Supply.NoSupply)
	require.Equal(t, "insufficient", r.State)
	require.Nil(t, r.Decision.RecommendedAccounts)
}

func TestQuotaForecastMembershipAndContendedSupply(t *testing.T) {
	now, cfg := quotaForecastExample()
	history, obs := forecastFixture(now, 2, 24, .5)
	// One disabled hour means observed throughput may exclude refused requests.
	for _, r := range history[80:84] {
		for i := range r.Observations {
			r.Observations[i].Status = "blocked"
		}
	}
	report := BuildQuotaForecast(cfg, now, history, obs, nil)
	require.Contains(t, report.Decision.ReasonCodes, "CONSTRAINED")
	require.Nil(t, report.Decision.RecommendedAccounts)

	history, obs = forecastFixture(now, 2, 24, .5)
	for i := 0; i < 88; i++ {
		history[i].Observations = history[i].Observations[:1]
	}
	// The rejoining account reports pre-entry usage. Only the next confirmed
	// in-pool observation can start a new segment.
	history[88].Observations[1].SevenDay.ObservedAt = forecastUTC(now.Add(-3 * time.Hour))
	old := 1.0
	history[88].Observations[1].SevenDay.UsedPP = &old
	hist := forecastBuildHistory(cfg, now, history, obs)
	require.Equal(t, .875, hist.hours[166].amount)
	require.Equal(t, 1.0, hist.hours[167].amount)
	report = BuildQuotaForecast(cfg, now, history, obs, nil)
	require.Contains(t, report.Decision.ReasonCodes, "MEMBERSHIP_CHANGED")
	require.Nil(t, report.Decision.RecommendedAccounts)
}

func TestQuotaForecastUnknownAndTemporaryBlocks(t *testing.T) {
	now, cfg := quotaForecastExample()
	history, obs := forecastFixture(now, 5, 24, .35)
	obs[4].SevenDay.Issue = "stale"
	r := BuildQuotaForecast(cfg, now, history, obs, nil)
	require.Equal(t, .8, *r.Quality.SnapshotCoverage)
	require.Equal(t, 1, r.Quality.StaleCount)
	require.Contains(t, r.Decision.ReasonCodes, "UNKNOWN_BALANCE")
	require.Nil(t, r.Decision.RecommendedAccounts)
	history, obs = forecastFixture(now, 2, 24, .1)
	obs[0].ResumeAt = forecastUTC(now.Add(5 * time.Hour))
	obs[0].Status = "blocked"
	used := 99.8
	obs[1].SevenDay.UsedPP = &used
	// Keep the adjacent delta realistic despite the lower opening balance.
	for _, run := range history {
		*run.Observations[1].SevenDay.UsedPP += 4.8
	}
	r = BuildQuotaForecast(cfg, now, history, obs, nil)
	require.True(t, r.BlockedRisk)
	require.Equal(t, 5.0, r.Supply.PendingPP)
	require.Equal(t, 0, *r.Decision.RecommendedAccounts)
	require.Nil(t, r.Buffered.FirstGapAt)
}

func TestQuotaForecastShortPressureIsIndependent(t *testing.T) {
	now, cfg := quotaForecastExample()
	history, obs := forecastFixture(now, 1, 24, .15)
	setShort := func(o *QuotaForecastObservation) {
		used := 95 - 20*now.Sub(*o.ObservedAt).Hours()
		o.FiveHour = QuotaForecastWindow{ObservedAt: o.ObservedAt, UsedPP: &used, LimitPP: 100, ResetAt: forecastUTC(now.Add(3 * time.Hour))}
	}
	for _, r := range history[88:] {
		setShort(&r.Observations[0])
	}
	setShort(&obs[0])
	r := BuildQuotaForecast(cfg, now, history, obs, nil)
	require.True(t, r.ShortRisk)
	require.Zero(t, *r.Decision.RecommendedAccounts)
	require.Nil(t, r.Buffered.FirstGapAt)
	require.Equal(t, now.Add(15*time.Minute), *r.Accounts[0].ShortLimitAt)
}

func TestQuotaForecastResetAndExpiryBoundaries(t *testing.T) {
	now, _ := quotaForecastExample()
	var demand [forecastHours]float64
	demand[0] = 5
	b := forecastBalance{remaining: 5, limit: 90, reset: now.Add(time.Hour)}
	result := forecastSimulate([]forecastBalance{b}, demand, now, now, "base", false)
	require.Nil(t, result.summary.FirstGapAt)
	require.Zero(t, result.balance[0])
	require.Equal(t, 90.0, result.balance[1])
	b.remaining = 35
	result = forecastSimulate([]forecastBalance{b}, demand, now, now, "base", false)
	require.Equal(t, 90.0, result.balance[1], "reset replaces unused balance")
	b.expiry = b.reset
	b.resume = b.reset
	result = forecastSimulate([]forecastBalance{b}, demand, now, now, "blocked", false)
	require.Equal(t, 5.0, result.summary.UnservedPP)
	require.Zero(t, result.balance[1])
	require.Zero(t, result.resets[1])
	require.Equal(t, 1, result.expires[1])
	// A reset during a known cooldown replenishes the balance only once.
	b.expiry = time.Time{}
	b.resume = now.Add(2 * time.Hour)
	result = forecastSimulate([]forecastBalance{b}, demand, now, now, "blocked", false)
	require.Equal(t, 90.0, result.pending[1])
	require.Equal(t, 90.0, result.balance[2])
}

func TestQuotaForecastBreaksAtResetsAndGaps(t *testing.T) {
	now, _ := quotaForecastExample()
	window := func(at time.Time, used float64, reset time.Time) QuotaForecastWindow {
		return QuotaForecastWindow{ObservedAt: &at, UsedPP: &used, ResetAt: &reset}
	}
	reset := now.Add(2 * time.Hour)
	for _, b := range []QuotaForecastWindow{
		window(now, 3, now.Add(168*time.Hour)), window(now, 0, reset),
		window(now, 97, reset.Add(6*time.Minute)), window(now.Add(-time.Hour), 97, reset),
	} {
		_, ok := forecastDelta(window(now.Add(-time.Hour), 96, reset), b)
		require.False(t, ok)
	}
	_, ok := forecastDelta(window(now.Add(-3*time.Hour), 90, reset), window(now, 96, reset))
	require.False(t, ok)
	rate, ok := forecastDelta(window(now.Add(-time.Hour), 90, reset), window(now, 96, reset.Add(3*time.Minute)))
	require.True(t, ok)
	require.Equal(t, 6.0, rate)
}

func TestQuotaForecastResetBoundaryResumesStableSegment(t *testing.T) {
	start := time.Now().UTC().Truncate(time.Hour)
	left := start.Add(-time.Hour)
	reset := start.Add(24 * time.Hour)
	window := func(at time.Time, used float64, resetAt time.Time) QuotaForecastWindow {
		return QuotaForecastWindow{ObservedAt: &at, UsedPP: &used, LimitPP: 100, ResetAt: &resetAt}
	}

	first := window(start, 10, reset)
	track := &forecastTrack{weekSince: start, shortSince: start, week: first}
	hist := &forecastHistory{}
	account := &forecastAccountHistory{}

	// A reset shift and balance decrease only terminate the old segment.
	boundary := window(start.Add(time.Hour), 5, reset.Add(time.Hour))
	hist.measure(track, account, QuotaForecastObservation{SevenDay: boundary}, left)
	require.Equal(t, boundary.ObservedAt, &track.weekSince)
	require.Zero(t, hist.hours[1].covered)

	// The first stable pair after the boundary is valid evidence again.
	stable := window(start.Add(2*time.Hour), 6, reset.Add(time.Hour))
	hist.measure(track, account, QuotaForecastObservation{SevenDay: stable}, left)
	require.Equal(t, 1.0, hist.hours[2].covered)

	// A decrease without a reset shift is also a boundary, but does not
	// disable later stable observations or make the decrease a negative rate.
	decrease := window(start.Add(3*time.Hour), 4, reset.Add(time.Hour))
	hist.measure(track, account, QuotaForecastObservation{SevenDay: decrease}, left)
	require.Zero(t, hist.hours[3].covered)
	stableAgain := window(start.Add(4*time.Hour), 5, reset.Add(time.Hour))
	hist.measure(track, account, QuotaForecastObservation{SevenDay: stableAgain}, left)
	require.Equal(t, 1.0, hist.hours[4].covered)
}

func TestQuotaForecastDailyPatternPreservesPhaseTotals(t *testing.T) {
	now, _ := quotaForecastExample()
	hist := &forecastHistory{}
	for i := range hist.hours {
		hist.hours[i] = forecastHourSample{covered: 1, expected: 1, wall: 1, amount: float64(i%24 + 1)}
	}
	rates := hist.rates(&QuotaForecastQuality{})
	demand := forecastDemand(rates, hist, now, time.FixedZone("UTC+8", 28800))
	for _, interval := range []struct {
		a, b int
		want float64
	}{
		{0, 6, .50*21.5 + .5*12.5}, {6, 24, .20*21.5 + .8*12.5}, {24, 168, 12.5},
	} {
		sum := 0.0
		for _, v := range demand[interval.a:interval.b] {
			sum += v
		}
		require.InDelta(t, interval.want, sum/float64(interval.b-interval.a), forecastEpsilon)
	}
	require.True(t, demand[23] > demand[6])
}

func TestQuotaForecastSpareReplayRounding(t *testing.T) {
	sim := forecastSimulation{summary: QuotaForecastScenario{UnservedPP: 100 + 1e-8}, gaps: []QuotaForecastGap{{UnservedPP: 100 + 1e-8}}}
	require.Equal(t, 1, *sim.count(100))
	require.Nil(t, sim.count(0))
	require.Nil(t, sim.count(math.SmallestNonzeroFloat64))
}

func TestQuotaForecastReserveAndAllocationSensitivity(t *testing.T) {
	now, cfg := quotaForecastExample()
	// 0.8 pp/hour keeps the pool solvent for 12.5 hours, but the
	// 20% buffer exhausts its 10 pp before the first reset at 12h.
	history, obs := forecastFixture(now, 2, 24, .4)
	r := BuildQuotaForecast(cfg, now, history, obs, nil)
	require.Equal(t, "reserve", r.Decision.Action)
	require.Equal(t, 0, *r.Base.RecommendedAccounts)
	require.Equal(t, 1, *r.Buffered.RecommendedAccounts)

	// Both have 5 pp. A is about to expire. Sending its traffic first
	// serves 9.6 pp until B resets, whereas sharing proportionally loses
	// half of A's balance on expiry. A single number would be misleading.
	cfg.SafetyPercent = 0
	for _, run := range history {
		run.Observations[1].SevenDay.ResetAt = forecastUTC(now.Add(12 * time.Hour))
	}
	obs[1].SevenDay.ResetAt = forecastUTC(now.Add(12 * time.Hour))
	obs[0].EndAt = forecastUTC(now.Add(6 * time.Hour))
	// The survivor has 100 pp for the remaining 156 hours. Restrict
	// spare capacity so the two dispatch policies differ by one purchase.
	cfg.NewAccountLimitPP = 25
	r = BuildQuotaForecast(cfg, now, history, obs, nil)
	require.Contains(t, r.Decision.ReasonCodes, "ALLOCATION_SENSITIVE")
	require.Nil(t, r.Decision.RecommendedAccounts)
	require.Equal(t, 1, *r.Decision.MinAccounts)
	require.Equal(t, 2, *r.Decision.MaxAccounts)
}

func TestQuotaForecastOnlyAdditionalStressIntervalsAreReported(t *testing.T) {
	now, _ := quotaForecastExample()
	var demand [forecastHours]float64
	demand[0], demand[1] = 1, 2
	stressed := []QuotaForecastGap{{StartAt: now, EndAt: now.Add(2 * time.Hour)}}
	control := []QuotaForecastGap{{StartAt: now.Add(30 * time.Minute), EndAt: now.Add(90 * time.Minute)}}
	extra := forecastExtraGaps(stressed, control, now, demand)
	require.Len(t, extra, 2)
	require.Equal(t, 0.5, extra[0].UnservedPP)
	require.Equal(t, 1.0, extra[1].UnservedPP)
}

func BenchmarkQuotaForecast168h(b *testing.B) {
	now, cfg := quotaForecastExample()
	for _, n := range []int{14, 100, 500} {
		b.Run(fmt.Sprintf("accounts-%d", n), func(b *testing.B) {
			history, obs := forecastFixture(now, n, 168, .2)
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				report := BuildQuotaForecast(cfg, now, history, obs, time.UTC)
				if len(report.Timeline) != 168 {
					b.Fatal("missing forecast")
				}
			}
		})
	}
}
