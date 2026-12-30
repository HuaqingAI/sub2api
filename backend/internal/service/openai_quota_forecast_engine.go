package service

import (
	"math"
	"slices"
	"sort"
	"time"
)

const forecastHours = 168

// Numerator and denominator use account-hours. The pool must also be
// observable for >=80% of wall time, even if a whole batch was missed.
type forecastHourSample struct {
	amount, covered, expected float64
	wall, constrained         float64
}

func (h forecastHourSample) valid() bool {
	return h.wall >= 0.8-forecastEpsilon && h.expected > 0 && h.covered >= 0.8*h.expected-forecastEpsilon
}

type forecastAccountHistory struct {
	recent                    [24]forecastHourSample
	shortAmount, shortCovered float64
	shortReset                time.Time
}

type forecastHistory struct {
	hours       [forecastHours]forecastHourSample
	accounts    map[int64]*forecastAccountHistory
	baseline    map[int64]bool
	constrained bool
}

func forecastEarlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func forecastLater(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// Each segment contributes once, split proportionally at exact UTC boundaries.
func forecastSplit(start, end, left time.Time, add func(int, float64)) {
	start = forecastLater(start, left)
	for start.Before(end) {
		i := int(start.Sub(left) / time.Hour)
		if i >= forecastHours {
			return
		}
		stop := forecastEarlier(end, left.Add(time.Duration(i+1)*time.Hour))
		add(i, stop.Sub(start).Hours())
		start = stop
	}
}

func (o QuotaForecastObservation) enabled() bool {
	return o.Status == "active" || o.Status == "blocked"
}

func (o QuotaForecastObservation) receiving() bool {
	return o.Status == "active" && (!o.SevenDay.valid() || o.SevenDay.remaining() > forecastEpsilon)
}

type forecastTrack struct {
	slot        int
	plan        string
	weekSince   time.Time
	shortSince  time.Time
	week, short QuotaForecastWindow
}

// A reset boundary or a decrease in the reported used balance gives no
// evidence for the interval that crosses it. The next reading becomes the
// anchor for a new segment; later stable readings can still contribute.
func forecastResetBoundary(a, b QuotaForecastWindow) bool {
	if !a.valid() || !b.valid() {
		return false
	}
	if *b.UsedPP < *a.UsedPP || !b.ObservedAt.Before(*a.ResetAt) {
		return true
	}
	shift := b.ResetAt.Sub(*a.ResetAt)
	if shift.Abs() <= 5*time.Minute {
		return false
	}
	// A rolling window can keep the countdown nearly constant while its
	// absolute reset advances with the observation clock. Treat that smooth
	// drift as the same window; large or inconsistent jumps remain boundaries.
	if shift > 0 && a.ResetAfterSeconds != nil && b.ResetAfterSeconds != nil {
		elapsed := b.ObservedAt.Sub(*a.ObservedAt)
		countdownDrift := float64(*b.ResetAfterSeconds - *a.ResetAfterSeconds)
		if elapsed > 0 && math.Abs(countdownDrift) <= 5*60 && math.Abs(shift.Seconds()-elapsed.Seconds()) <= 5*60 {
			return false
		}
	}
	return true
}

func forecastDelta(a, b QuotaForecastWindow) (float64, bool) {
	if !a.valid() || !b.valid() {
		return 0, false
	}
	elapsed := b.ObservedAt.Sub(*a.ObservedAt)
	diff := *b.UsedPP - *a.UsedPP
	if elapsed <= 0 || elapsed > 2*time.Hour || forecastResetBoundary(a, b) {
		return 0, false
	}
	return diff / elapsed.Hours(), true
}

func (hist *forecastHistory) measure(t *forecastTrack, h *forecastAccountHistory, o QuotaForecastObservation, left time.Time) {
	if forecastResetBoundary(t.week, o.SevenDay) {
		// Do not let a reset/decrease invalidate the next segment. The current
		// reading is only an anchor; it is not itself a consumption delta.
		t.weekSince = *o.SevenDay.ObservedAt
	} else if rate, ok := forecastDelta(t.week, o.SevenDay); ok && !t.week.ObservedAt.Before(t.weekSince) {
		forecastSplit(*t.week.ObservedAt, *o.SevenDay.ObservedAt, left, func(i int, d float64) {
			hist.hours[i].covered += d
			hist.hours[i].amount += rate * d
			if i >= 144 {
				h.recent[i-144].covered += d
				h.recent[i-144].amount += rate * d
			}
		})
	}
	if b := o.FiveHour; b.valid() {
		if h.shortReset.Sub(*b.ResetAt).Abs() > 5*time.Minute {
			h.shortCovered = 0
			h.shortAmount = 0
			h.shortReset = *b.ResetAt
		}
		if forecastResetBoundary(t.short, b) {
			t.shortSince = *b.ObservedAt
		} else if rate, ok := forecastDelta(t.short, b); ok && !t.short.ObservedAt.Before(t.shortSince) {
			start := forecastLater(*t.short.ObservedAt, left.Add(166*time.Hour))
			if b.ObservedAt.After(start) {
				d := b.ObservedAt.Sub(start).Hours()
				h.shortCovered += d
				h.shortAmount += rate * d
			}
		}
	}
	// A missing intermediate read provides no evidence of a reset or of zero consumption.
	if o.SevenDay.valid() && (t.week.ObservedAt == nil || o.SevenDay.ObservedAt.After(*t.week.ObservedAt)) {
		t.week = o.SevenDay
	}
	if o.FiveHour.valid() && (t.short.ObservedAt == nil || o.FiveHour.ObservedAt.After(*t.short.ObservedAt)) {
		t.short = o.FiveHour
	}
}

func forecastRuns(settings QuotaForecastSettings, now time.Time, runs []QuotaForecastRun, obs []QuotaForecastObservation) []QuotaForecastRun {
	bucket := now.Truncate(quotaForecastInterval)
	bySlot := make(map[time.Time]QuotaForecastRun, len(runs))
	for _, r := range runs {
		if r.ScopeID != "" && r.ScopeID != settings.ScopeID || r.ModelVersion != 0 && r.ModelVersion != QuotaForecastModelVersion {
			continue
		}
		if r.BucketAt.IsZero() {
			r.BucketAt = r.AsOf.Truncate(quotaForecastInterval)
		}
		r.BucketAt = r.BucketAt.UTC()
		if r.AsOf.IsZero() {
			r.AsOf = r.BucketAt
		}
		if !r.BucketAt.Before(bucket) || now.Sub(r.BucketAt) > 170*time.Hour || !r.AsOf.Before(now) {
			continue
		}
		if old, ok := bySlot[r.BucketAt]; !ok || !r.GeneratedAt.Before(old.GeneratedAt) {
			bySlot[r.BucketAt] = r
		}
	}
	out := make([]QuotaForecastRun, 0, len(bySlot)+1)
	for _, r := range bySlot {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].BucketAt.Before(out[j].BucketAt) })
	return append(out, QuotaForecastRun{BucketAt: bucket, AsOf: now, Observations: obs})
}

func forecastBuildHistory(settings QuotaForecastSettings, now time.Time, history []QuotaForecastRun, obs []QuotaForecastObservation) *forecastHistory {
	left := now.Add(-forecastHours * time.Hour)
	runs := forecastRuns(settings, now, history, obs)
	hist := &forecastHistory{accounts: map[int64]*forecastAccountHistory{}}
	tracks := map[int64]*forecastTrack{}
	// Invalidate both readings if the same timestamp was later contradicted.
	type conflict struct {
		id int64
		at time.Time
	}
	conflicts := map[conflict]bool{}
	for _, r := range runs {
		for _, o := range r.Observations {
			if w := o.SevenDay; w.Issue == "window_conflict" && w.ObservedAt != nil {
				conflicts[conflict{o.AccountID, w.ObservedAt.UTC()}] = true
			}
		}
	}
	for i, r := range runs {
		baseline := r.BucketAt.Equal(now.Truncate(quotaForecastInterval).Add(-24 * time.Hour))
		if baseline {
			hist.baseline = map[int64]bool{}
		}
		adjacency := i > 0 && r.BucketAt.Sub(runs[i-1].BucketAt) == quotaForecastInterval
		var end time.Time
		if i+1 < len(runs) && runs[i+1].BucketAt.Sub(r.BucketAt) == quotaForecastInterval {
			end = runs[i+1].AsOf
		}
		receiving := false
		for _, o := range r.Observations {
			if o.PlanKey != settings.PlanKey {
				continue
			}
			id := o.AccountID
			if baseline {
				hist.baseline[id] = true
			}
			if o.SevenDay.ObservedAt != nil && conflicts[conflict{id, o.SevenDay.ObservedAt.UTC()}] {
				o.SevenDay.Issue = "window_conflict"
			}
			if !o.receiving() {
				// A confirmed final reading at the weekly limit closes the previous active interval.
				if t := tracks[id]; t != nil && adjacency && t.slot == i-1 && o.Status == "active" && o.SevenDay.valid() {
					hist.measure(t, hist.accounts[id], o, left)
				}
				delete(tracks, id)
				continue
			}
			receiving = true
			h := hist.accounts[id]
			if h == nil {
				h = &forecastAccountHistory{}
				hist.accounts[id] = h
			}
			t := tracks[id]
			if t == nil || !adjacency || t.slot != i-1 || t.plan != o.PlanKey {
				t = &forecastTrack{weekSince: r.AsOf, shortSince: r.AsOf, plan: o.PlanKey}
				tracks[id] = t
				h.shortCovered, h.shortAmount = 0, 0
			}
			t.slot = i
			hist.measure(t, h, o, left)
			forecastSplit(r.AsOf, end, left, func(j int, d float64) {
				hist.hours[j].expected += d
				if j >= 144 {
					h.recent[j-144].expected += d
					h.recent[j-144].wall += d
				}
			})
		}
		forecastSplit(r.AsOf, end, left, func(j int, d float64) {
			if receiving {
				hist.hours[j].wall += d
			} else {
				hist.hours[j].constrained += d
			}
		})
	}
	for _, h := range hist.hours[162:] {
		if h.constrained >= 1-forecastEpsilon {
			hist.constrained = true
		}
	}
	return hist
}

func forecastRate(samples []forecastHourSample, minimum int) (*float64, int) {
	total, n := 0.0, 0
	for _, h := range samples {
		if h.valid() {
			total += h.amount
			n++
		}
	}
	if n < minimum {
		return nil, n
	}
	avg := total / float64(n)
	return &avg, n
}

func (h *forecastHistory) rates(q *QuotaForecastQuality) QuotaForecastRates {
	var r QuotaForecastRates
	r.H6, q.ValidHours6 = forecastRate(h.hours[162:], 4)
	r.H24, q.ValidHours24 = forecastRate(h.hours[144:], 18)
	r.H72, _ = forecastRate(h.hours[96:], 54)
	r.H168, _ = forecastRate(h.hours[:], 126)
	var numerator, denominator float64
	for _, s := range h.hours[144:] {
		numerator += s.covered
		denominator += s.expected
	}
	if denominator > 0 {
		coverage := math.Min(1, numerator/denominator)
		q.Coverage24h = &coverage
	}
	return r
}

func forecastDemand(r QuotaForecastRates, hist *forecastHistory, now time.Time, loc *time.Location) [forecastHours]float64 {
	var demand [forecastHours]float64
	if loc == nil {
		loc = time.UTC
	}
	var factors [24]float64
	var counts [24]int
	for i, h := range hist.hours {
		if !h.valid() {
			continue
		}
		hour := now.Add(time.Duration(i-forecastHours) * time.Hour).In(loc).Hour()
		factors[hour] += h.amount
		counts[hour]++
	}
	var mean float64
	if r.H168 != nil && *r.H168 > 0 {
		for i, n := range counts {
			if n < 3 {
				mean = 0
				break
			}
			factors[i] /= float64(n)
			mean += factors[i] / 24
		}
	}
	for i := range factors {
		if mean <= 0 {
			factors[i] = 1
		} else {
			factors[i] = math.Max(0.5, math.Min(2, factors[i]/mean))
		}
	}
	rates := []*float64{r.H6, r.H24, r.H72, r.H168}
	for _, phase := range []struct {
		start, end int
		weights    [4]float64
	}{
		{0, 6, [4]float64{50, 30, 15, 5}},
		{6, 24, [4]float64{20, 45, 25, 10}},
		{24, 168, [4]float64{0, 40, 35, 25}},
	} {
		var total, weight float64
		for j, v := range rates {
			if v != nil {
				total += phase.weights[j] * *v
				weight += phase.weights[j]
			}
		}
		// An R6-only curve is exploratory. No purchase count is published.
		if weight == 0 && r.H6 != nil {
			total = *r.H6
			weight = 1
		}
		if weight == 0 {
			continue
		}
		sum := 0.0
		for i := phase.start; i < phase.end; i++ {
			demand[i] = factors[now.Add(time.Duration(i)*time.Hour).In(loc).Hour()]
			sum += demand[i]
		}
		for i := phase.start; i < phase.end; i++ {
			demand[i] *= total / weight * float64(phase.end-phase.start) / sum
		}
	}
	return demand
}

type forecastBalance struct {
	remaining, limit                            float64
	reset, expiry, resume, shortStart, shortEnd time.Time
}

func (b forecastBalance) priority() time.Time {
	if b.reset.IsZero() || (!b.expiry.IsZero() && b.expiry.Before(b.reset)) {
		return b.expiry
	}
	return b.reset
}

func forecastAccountRow(o QuotaForecastObservation, h *forecastAccountHistory, now time.Time) QuotaForecastAccount {
	row := QuotaForecastAccount{
		AccountID: o.AccountID, Shared: o.Shared, Status: o.Status, ObservedAt: o.ObservedAt, EndAt: o.EndAt, ResumeAt: o.ResumeAt,
		FiveHour: o.FiveHour, SevenDay: o.SevenDay, Outlook: "insufficient",
	}
	if !o.enabled() {
		return row
	}
	if w := o.SevenDay; w.valid() && w.ResetAt.After(now) {
		remain := w.remaining()
		budget := remain * 24 / w.ResetAt.Sub(now).Hours()
		row.RemainingPP = &remain
		row.DailyBudgetPP = &budget
		if h != nil {
			if rate, _ := forecastRate(h.recent[:], 18); rate != nil && *rate > 0 {
				horizon := *w.ResetAt
				row.Outlook = "reset_first"
				if o.EndAt != nil && !o.EndAt.After(horizon) {
					horizon = *o.EndAt
					row.Outlook = "expiry_first"
				}
				if hours := remain / *rate; hours < horizon.Sub(now).Hours() {
					row.EstimatedLimitAt = forecastUTC(now.Add(time.Duration(math.Round(hours * float64(time.Hour)))))
					row.Outlook = "early_limit"
				}
			}
		}
	}
	if f := o.FiveHour; o.Status == "active" && f.valid() && h != nil && h.shortCovered >= 1-forecastEpsilon && h.shortAmount > 0 && h.shortReset.Sub(*f.ResetAt).Abs() <= 5*time.Minute {
		hours := f.remaining() * h.shortCovered / h.shortAmount
		if hours < f.ResetAt.Sub(now).Hours() && hours <= 5 {
			row.ShortLimitAt = forecastUTC(now.Add(time.Duration(math.Round(hours * float64(time.Hour)))))
		}
	}
	return row
}

func forecastBalances(accounts []QuotaForecastAccount, fullUnknown bool) []forecastBalance {
	balances := make([]forecastBalance, 0, len(accounts))
	for _, a := range accounts {
		if a.Status != "active" && a.Status != "blocked" {
			continue
		}
		b := forecastBalance{limit: a.SevenDay.LimitPP}
		if a.RemainingPP != nil {
			b.remaining = *a.RemainingPP
			b.reset = *a.SevenDay.ResetAt
		} else if fullUnknown {
			b.remaining = b.limit
			if a.SevenDay.Issue == "stale" && a.SevenDay.ResetAt != nil {
				b.reset = *a.SevenDay.ResetAt
			}
		} else {
			continue
		}
		if a.EndAt != nil {
			b.expiry = *a.EndAt
		}
		if a.ResumeAt != nil {
			b.resume = *a.ResumeAt
		}
		if a.ShortLimitAt != nil {
			b.shortStart = *a.ShortLimitAt
			b.shortEnd = *a.FiveHour.ResetAt
		}
		balances = append(balances, b)
	}
	return balances
}

type forecastSimulation struct {
	summary                QuotaForecastScenario
	gaps, preArrival       []QuotaForecastGap
	before                 float64
	balance, pending, loss [forecastHours]float64
	resets, expires        [forecastHours]int
}

func forecastGap(gaps []QuotaForecastGap, g QuotaForecastGap) []QuotaForecastGap {
	if n := len(gaps); n > 0 && gaps[n-1].EndAt.Equal(g.StartAt) {
		gaps[n-1].EndAt = g.EndAt
		gaps[n-1].UnservedPP += g.UnservedPP
		return gaps
	}
	return append(gaps, g)
}

// In the weekly counterfactual ("base"/"buffered"), temporary interruptions
// are lifted. The two stress tests add known blocks, then inferred 5h limits.
func forecastSimulate(input []forecastBalance, demand [forecastHours]float64, now, arrival time.Time, scenario string, earliest bool) forecastSimulation {
	var sim forecastSimulation
	balances := slices.Clone(input)
	ends := make([]time.Time, 0, forecastHours+len(balances)*4+2)
	stop := now.Add(forecastHours * time.Hour)
	for i := 1; i <= forecastHours; i++ {
		ends = append(ends, now.Add(time.Duration(i)*time.Hour))
	}
	addEvent := func(t time.Time) {
		if t.After(now) && t.Before(stop) {
			ends = append(ends, t)
		}
	}
	addEvent(arrival)
	for _, b := range balances {
		addEvent(b.reset)
		addEvent(b.expiry)
		if scenario == "blocked" || scenario == "short" {
			addEvent(b.resume)
		}
		if scenario == "short" {
			addEvent(b.shortStart)
			addEvent(b.shortEnd)
		}
	}
	sort.Slice(ends, func(i, j int) bool { return ends[i].Before(ends[j]) })
	active := make([]int, 0, len(balances))
	start := now
	for _, end := range ends {
		if !end.After(start) {
			continue
		}
		hour := int(start.Sub(now) / time.Hour)
		available, pending := 0.0, 0.0
		active = active[:0]
		for i := range balances {
			b := &balances[i]
			if !b.expiry.IsZero() && !b.expiry.After(start) {
				if b.expiry.Equal(start) {
					sim.expires[hour]++
				}
				continue
			}
			if b.reset.Equal(start) {
				b.remaining = b.limit
				b.reset = time.Time{}
				sim.resets[hour]++
			}
			if b.remaining <= 0 {
				continue
			}
			if (scenario == "blocked" || scenario == "short") && b.resume.After(start) ||
				scenario == "short" && !start.Before(b.shortStart) && start.Before(b.shortEnd) {
				pending += b.remaining
				continue
			}
			active = append(active, i)
			available += b.remaining
		}
		need := demand[hour] * end.Sub(start).Hours()
		taken := math.Min(available, need)
		if taken > 0 {
			if earliest {
				sort.SliceStable(active, func(i, j int) bool {
					a, b := balances[active[i]].priority(), balances[active[j]].priority()
					return !a.IsZero() && (b.IsZero() || a.Before(b))
				})
				left := taken
				for _, i := range active {
					used := math.Min(left, balances[i].remaining)
					balances[i].remaining -= used
					left -= used
					if left <= 0 {
						break
					}
				}
			} else {
				for _, i := range active {
					balances[i].remaining *= 1 - taken/available
				}
			}
		}
		sim.balance[hour] = available - taken
		sim.pending[hour] = pending
		if loss := need - taken; loss > forecastEpsilon {
			at := start.Add(time.Duration(math.Round(float64(end.Sub(start)) * available / need)))
			reason := "GAP_BEFORE_RESET"
			switch scenario {
			case "short":
				reason = "SHORT_RISK"
			case "blocked":
				reason = "BLOCKED_RISK"
			}
			g := QuotaForecastGap{Scenario: scenario, StartAt: at, EndAt: end, UnservedPP: loss, Reason: reason}
			sim.gaps = forecastGap(sim.gaps, g)
			sim.loss[hour] += loss
			if sim.summary.FirstGapAt == nil {
				sim.summary.FirstGapAt = &at
			}
			sim.summary.UnservedPP += loss
			if !end.After(arrival) {
				sim.before += loss
				g.Scenario = "pre_arrival"
				g.Reason = "PRE_ARRIVAL_GAP"
				sim.preArrival = forecastGap(sim.preArrival, g)
			}
		}
		start = end
	}
	for _, g := range sim.gaps {
		sim.summary.LongestGapHours = math.Max(sim.summary.LongestGapHours, g.EndAt.Sub(g.StartAt).Hours())
	}
	return sim
}

// Spare accounts only serve unmet demand after delivery. The reserves are
// never refreshed inside this horizon. Replay both bounds before giving a count.
func (s *forecastSimulation) count(capacity float64) *int {
	if !(capacity > 0 && capacity <= 100) {
		return nil
	}
	proposed := math.Ceil(math.Max(0, s.summary.UnservedPP-s.before-forecastEpsilon) / capacity)
	if proposed >= float64(math.MaxInt) {
		return nil
	}
	n := int(proposed)
	covers := func(count int) bool {
		remaining := float64(count)*capacity + s.before
		for _, g := range s.gaps {
			remaining -= g.UnservedPP
		}
		return remaining >= -forecastEpsilon
	}
	if !covers(n) || n > 0 && covers(n-1) {
		return nil
	}
	return &n
}

func forecastAction(base, safe *forecastSimulation) string {
	switch {
	case safe.before > forecastEpsilon:
		return "urgent"
	case base.summary.FirstGapAt != nil:
		return "buy"
	case safe.summary.FirstGapAt != nil:
		return "reserve"
	default:
		return "none"
	}
}

// A gap that also exists in the control is already explained by the weekly
// balance. Only retain the portions introduced by the additional restriction.
func forecastExtraGaps(stress, control []QuotaForecastGap, now time.Time, demand [forecastHours]float64) []QuotaForecastGap {
	var extra []QuotaForecastGap
	for _, gap := range stress {
		add := func(start, end time.Time) {
			piece := gap
			piece.StartAt, piece.EndAt, piece.UnservedPP = start, end, 0
			forecastSplit(start, end, now, func(i int, d float64) { piece.UnservedPP += demand[i] * d })
			if piece.UnservedPP > forecastEpsilon {
				extra = append(extra, piece)
			}
		}
		start := gap.StartAt
		for _, other := range control {
			if !other.StartAt.Before(gap.EndAt) {
				break
			}
			if other.StartAt.After(start) {
				add(start, other.StartAt)
			}
			start = forecastLater(start, other.EndAt)
			if !start.Before(gap.EndAt) {
				break
			}
		}
		if start.Before(gap.EndAt) {
			add(start, gap.EndAt)
		}
	}
	return extra
}

func forecastAddReason(r *QuotaForecastReport, code string) {
	if !slices.Contains(r.Decision.ReasonCodes, code) {
		r.Decision.ReasonCodes = append(r.Decision.ReasonCodes, code)
	}
}

func forecastChanged(baseline map[int64]bool, obs []QuotaForecastObservation) bool {
	if len(baseline) == 0 {
		return false
	}
	changes := len(baseline)
	for _, o := range obs {
		if baseline[o.AccountID] {
			changes--
		} else {
			changes++
		}
	}
	return changes*5 > len(baseline)
}

func forecastScope(r *QuotaForecastReport, hist *forecastHistory, obs []QuotaForecastObservation) bool {
	quality, supply := &r.Quality, &r.Supply
	var active, known, unknownAvailable int
	trusted := true
	for _, o := range obs {
		h := hist.accounts[o.AccountID]
		a := forecastAccountRow(o, h, r.AsOf)
		r.Accounts = append(r.Accounts, a)
		if o.GlobalLimitPP > 0 {
			supply.NewAccountLimitPP = math.Min(supply.NewAccountLimitPP, o.GlobalLimitPP)
		}
		if o.Shared {
			r.Scope.SharedCount++
		}
		if o.NoCommonGroup {
			forecastAddReason(r, "NO_COMMON_GROUP")
			trusted = false
		}
		switch o.Status {
		case "identity_conflict", "duplicate":
			forecastAddReason(r, "IDENTITY_CONFLICT")
			quality.UnknownCount++
			unknownAvailable++
			trusted = false
			continue
		case "unknown_block":
			quality.UnknownCount++
			unknownAvailable++
			trusted = false
			forecastAddReason(r, "UNKNOWN_BALANCE")
			continue
		}
		if !o.enabled() {
			continue
		}
		if o.Status == "active" {
			active++
		}
		if !o.FiveHour.valid() || h == nil || h.shortCovered < 1-forecastEpsilon {
			quality.ShortUnknownCount++
		}
		if a.RemainingPP == nil {
			quality.UnknownCount++
			if o.Status == "active" {
				unknownAvailable++
			}
			if o.SevenDay.Issue == "stale" || o.SevenDay.Issue == "pending_reset" {
				quality.StaleCount++
			}
			continue
		}
		if quality.LastObservedAt == nil || o.SevenDay.ObservedAt.After(*quality.LastObservedAt) {
			quality.LastObservedAt = o.SevenDay.ObservedAt
		}
		if o.Status == "blocked" {
			if o.ResumeAt != nil && (o.EndAt == nil || o.EndAt.After(*o.ResumeAt)) {
				supply.PendingPP += *a.RemainingPP
			}
		} else {
			known++
			if *a.RemainingPP > forecastEpsilon {
				supply.AvailableCount++
				supply.AvailablePP += *a.RemainingPP
			}
		}
		if !o.SevenDay.ResetAt.After(r.AsOf.Add(24*time.Hour)) && (o.EndAt == nil || o.EndAt.After(*o.SevenDay.ResetAt)) {
			supply.Resets24h++
		}
	}
	if active > 0 {
		v := float64(known) / float64(active)
		quality.SnapshotCoverage = &v
	}
	if active == 0 || known*5 < active*4 {
		trusted = false
		forecastAddReason(r, "LOW_COVERAGE")
	}
	supply.NoSupply = supply.AvailableCount == 0 && unknownAvailable == 0
	if supply.NoSupply {
		forecastAddReason(r, "NO_SUPPLY")
	}
	if hist.constrained {
		trusted = false
		forecastAddReason(r, "CONSTRAINED")
	}
	if len(hist.baseline) == 0 {
		forecastAddReason(r, "NO_BASELINE")
	} else if forecastChanged(hist.baseline, obs) {
		trusted = false
		forecastAddReason(r, "MEMBERSHIP_CHANGED")
	}
	forecastAddReason(r, "SHARED_TIMESTAMP")
	return trusted
}

func forecastTimeline(r *QuotaForecastReport, base, safe, blocked *forecastSimulation, demand, buffered [forecastHours]float64) {
	r.Timeline = make([]QuotaForecastHour, forecastHours)
	for i := range r.Timeline {
		t := r.AsOf.Add(time.Duration(i) * time.Hour)
		r.Timeline[i] = QuotaForecastHour{
			StartAt: t, EndAt: t.Add(time.Hour), BaseDemandPP: demand[i], BufferedDemandPP: buffered[i],
			BaseBalancePP: base.balance[i], BufferedBalancePP: safe.balance[i], PendingPP: blocked.pending[i],
			ResetCount: base.resets[i], ExpiryCount: base.expires[i], BaseGapPP: base.loss[i], BufferedGapPP: safe.loss[i],
		}
	}
	r.Gaps = append(r.Gaps, base.gaps...)
	r.Gaps = append(r.Gaps, safe.gaps...)
	r.Gaps = append(r.Gaps, safe.preArrival...)
}

func forecastStress(r *QuotaForecastReport, balances []forecastBalance, safe *forecastSimulation, buffered [forecastHours]float64, arrival time.Time) *forecastSimulation {
	hasBlock, hasShort := false, false
	for _, b := range balances {
		hasBlock = hasBlock || !b.resume.IsZero()
		hasShort = hasShort || !b.shortStart.IsZero()
	}
	blocked := safe
	if hasBlock {
		b := forecastSimulate(balances, buffered, r.AsOf, arrival, "blocked", false)
		blocked = &b
		if extra := forecastExtraGaps(b.gaps, safe.gaps, r.AsOf, buffered); len(extra) > 0 {
			r.BlockedRisk = true
			forecastAddReason(r, "BLOCKED_RISK")
			r.Gaps = append(r.Gaps, extra...)
		}
	}
	if hasShort {
		for i := 5; i < forecastHours; i++ {
			buffered[i] = 0
		}
		short := forecastSimulate(balances, buffered, r.AsOf, arrival, "short", false)
		if extra := forecastExtraGaps(short.gaps, blocked.gaps, r.AsOf, buffered); len(extra) > 0 {
			r.ShortRisk = true
			forecastAddReason(r, "SHORT_RISK")
			r.Gaps = append(r.Gaps, extra...)
		}
	}
	return blocked
}

func forecastDecide(r *QuotaForecastReport, s QuotaForecastSettings, hist *forecastHistory, loc *time.Location, trusted bool) {
	now := r.AsOf
	lead := time.Duration(math.Round(s.LeadHours * float64(time.Hour)))
	arrival := now.Add(lead)
	demand := forecastDemand(r.DemandPPPerHour, hist, now, loc)
	buffered := demand
	for i := range buffered {
		buffered[i] *= 1 + s.SafetyPercent/100
	}
	balances := forecastBalances(r.Accounts, false)
	base := forecastSimulate(balances, demand, now, arrival, "base", false)
	safe := forecastSimulate(balances, buffered, now, arrival, "buffered", false)
	blocked := forecastStress(r, balances, &safe, buffered, arrival)
	forecastTimeline(r, &base, &safe, blocked, demand, buffered)
	r.Base, r.Buffered = base.summary, safe.summary
	decision := &r.Decision
	decision.PreArrivalGapPP = safe.before
	if base.summary.FirstGapAt != nil {
		forecastAddReason(r, "GAP_BEFORE_RESET")
	} else if safe.summary.FirstGapAt != nil {
		forecastAddReason(r, "SAFETY_MARGIN")
	}
	if safe.before > forecastEpsilon {
		forecastAddReason(r, "PRE_ARRIVAL_GAP")
	}
	if !trusted {
		return
	}
	capacity := r.Supply.NewAccountLimitPP
	nBase, nSafe := base.count(capacity), safe.count(capacity)
	altBase := forecastSimulate(balances, demand, now, arrival, "base", true)
	altSafe := forecastSimulate(balances, buffered, now, arrival, "buffered", true)
	nAltBase, nAltSafe := altBase.count(capacity), altSafe.count(capacity)
	if nBase == nil || nSafe == nil || nAltBase == nil || nAltSafe == nil {
		forecastAddReason(r, "INVALID_LIMIT")
		r.State = "insufficient"
		return
	}
	action := forecastAction(&base, &safe)
	if r.Quality.UnknownCount > 0 {
		full := forecastBalances(r.Accounts, true)
		optimistic := forecastSimulate(full, buffered, now, arrival, "buffered", false)
		optimisticBase := forecastSimulate(full, demand, now, arrival, "base", false)
		n, nB := optimistic.count(capacity), optimisticBase.count(capacity)
		if n == nil || nB == nil || *n != *nSafe || *nB != *nBase || forecastAction(&optimisticBase, &optimistic) != action {
			forecastAddReason(r, "UNKNOWN_BALANCE")
			r.State = "insufficient"
			return
		}
	}
	if *nAltSafe != *nSafe || *nAltBase != *nBase {
		if *nAltSafe != *nSafe {
			decision.MinAccounts, decision.MaxAccounts = nAltSafe, nSafe
			if *nAltSafe > *nSafe {
				decision.MinAccounts, decision.MaxAccounts = nSafe, nAltSafe
			}
		}
		forecastAddReason(r, "ALLOCATION_SENSITIVE")
		r.State = "insufficient"
		return
	}
	first := safe.summary.FirstGapAt
	if t := altSafe.summary.FirstGapAt; t != nil && (first == nil || t.Before(*first)) {
		first = t
	}
	if first != nil {
		decision.OrderBy = forecastUTC(first.Add(-lead))
	}
	if altSafe.before > safe.before+forecastEpsilon {
		decision.PreArrivalGapPP = altSafe.before
		action = "urgent"
		forecastAddReason(r, "PRE_ARRIVAL_GAP")
	}
	r.State = "ready"
	r.Quality.Confidence = "medium"
	decision.Action = action
	decision.RecommendedAccounts = nSafe
	r.Base.RecommendedAccounts = nBase
	r.Buffered.RecommendedAccounts = nSafe
}

// BuildQuotaForecast is deterministic for an explicit time, location and set
// of observations. It does not access the clock, settings or the scheduler.
func BuildQuotaForecast(settings QuotaForecastSettings, now time.Time, history []QuotaForecastRun, observations []QuotaForecastObservation, loc *time.Location) *QuotaForecastReport {
	now = now.UTC()
	settings.PlanKey = NormalizeQuotaForecastPlan(settings.PlanKey)
	r := &QuotaForecastReport{
		State: "warming_up", Mode: settings.Mode, ScopeID: settings.ScopeID, PolicyID: settings.PolicyID,
		BucketAt: now.Truncate(quotaForecastInterval), AsOf: now, GeneratedAt: now, ValidUntil: now.Add(quotaForecastLifetime),
		Scope:    QuotaForecastScope{GroupID: settings.GroupID, PlanKey: settings.PlanKey, AccountCount: len(observations)},
		Quality:  QuotaForecastQuality{Confidence: "low"},
		Supply:   QuotaForecastSupply{NewAccountLimitPP: settings.NewAccountLimitPP},
		Decision: QuotaForecastDecision{Action: "review", ReasonCodes: []string{}},
	}
	if settings.Mode == "off" {
		r.State = "off"
		return r
	}
	if len(observations) == 0 {
		r.State = "empty"
		forecastAddReason(r, "EMPTY_POOL")
		return r
	}
	hist := forecastBuildHistory(settings, now, history, observations)
	trusted := forecastScope(r, hist, observations)
	rates := hist.rates(&r.Quality)
	r.DemandPPPerHour = rates
	if !trusted {
		r.State = "insufficient"
	}
	switch {
	case rates.H24 == nil:
		forecastAddReason(r, "NO_HISTORY")
		if hist.baseline != nil {
			r.State = "insufficient"
		}
		trusted = false
	case *rates.H24 == 0:
		forecastAddReason(r, "NO_INCREMENT")
		r.State = "insufficient"
		trusted = false
	case rates.H6 == nil:
		forecastAddReason(r, "LOW_COVERAGE")
		r.State = "insufficient"
		trusted = false
	}
	if rates.H6 != nil || rates.H24 != nil {
		forecastDecide(r, settings, hist, loc, trusted)
	}
	return r
}
