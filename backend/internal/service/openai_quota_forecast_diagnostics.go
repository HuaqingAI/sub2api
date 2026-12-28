package service

import (
	"encoding/json"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	quotaForecastDiagnosticsLookback = 26 * time.Hour
	quotaForecastDiagnosticsSamples  = 8
)

// QuotaForecastDiagnostics is an on-demand view. Only the projection below may
// leave the service. The live read is never counted as another completed run.
type QuotaForecastDiagnostics struct {
	GeneratedAt time.Time                         `json:"generated_at"`
	Settings    QuotaForecastSettings             `json:"settings"`
	History     QuotaForecastDiagnosticsHistory   `json:"history"`
	Accounts    []QuotaForecastDiagnosticsAccount `json:"accounts"`
}

type QuotaForecastDiagnosticsHistory struct {
	StartAt       time.Time `json:"start_at"`
	EndAt         time.Time `json:"end_at"`
	ExpectedSlots int       `json:"expected_slots"`
	RecordedSlots int       `json:"recorded_slots"`
	MissingSlots  int       `json:"missing_slots"`
}

type QuotaForecastDiagnosticsAccount struct {
	AccountID     int64                           `json:"account_id"`
	Status        string                          `json:"status"`
	NoCommonGroup bool                            `json:"no_common_group"`
	RawUpdatedAt  QuotaForecastDiagnosticScalar   `json:"raw_updated_at"`
	FiveHour      QuotaForecastDiagnosticWindow   `json:"five_hour"`
	SevenDay      QuotaForecastDiagnosticWindow   `json:"seven_day"`
	Samples       []QuotaForecastDiagnosticSample `json:"samples"`
}

type QuotaForecastDiagnosticScalar struct {
	Type  string  `json:"type"`
	Value *string `json:"value"`
}

type QuotaForecastDiagnosticRaw struct {
	UsedPercent       QuotaForecastDiagnosticScalar `json:"used_percent"`
	WindowMinutes     QuotaForecastDiagnosticScalar `json:"window_minutes"`
	ResetAt           QuotaForecastDiagnosticScalar `json:"reset_at"`
	ResetAfterSeconds QuotaForecastDiagnosticScalar `json:"reset_after_seconds"`
}

type QuotaForecastDiagnosticWindow struct {
	Raw     QuotaForecastDiagnosticRaw     `json:"raw"`
	Current QuotaForecastDiagnosticReading `json:"current"`
	Stats   QuotaForecastDiagnosticStats   `json:"stats"`
	Codes   []string                       `json:"codes"`
}

type QuotaForecastDiagnosticStats struct {
	Samples        int `json:"samples"`
	ValidSamples   int `json:"valid_samples"`
	RepeatObserved int `json:"repeat_observed"`
	GapsOver2h     int `json:"gaps_over_2h"`
	ResetShifts    int `json:"reset_shifts"`
	UsageDecreases int `json:"usage_decreases"`
	TrendPairs     int `json:"trend_pairs"`
}

type QuotaForecastDiagnosticReading struct {
	UsedPP            *float64   `json:"used_pp"`
	LimitPP           float64    `json:"limit_pp"`
	ObservedAt        *time.Time `json:"observed_at"`
	ResetAt           *time.Time `json:"reset_at"`
	ResetAfterSeconds *int       `json:"reset_after_seconds"`
	Issue             string     `json:"issue"`
}

type QuotaForecastDiagnosticSample struct {
	BucketAt time.Time                      `json:"bucket_at"`
	AsOf     time.Time                      `json:"as_of"`
	Status   string                         `json:"status"`
	FiveHour QuotaForecastDiagnosticReading `json:"five_hour"`
	SevenDay QuotaForecastDiagnosticReading `json:"seven_day"`
}

type QuotaForecastDiagnosticsBuilder struct {
	collector *QuotaForecastCollector
	runs      []QuotaForecastRun
	rows      []QuotaForecastDiagnosticsAccount
	history   QuotaForecastDiagnosticsHistory
}

func NewQuotaForecastDiagnosticsBuilder(cfg QuotaForecastSettings, now time.Time, history []QuotaForecastRun, thresholds map[string]int, autoPause OpsOpenAIAccountQuotaAutoPauseSettings) *QuotaForecastDiagnosticsBuilder {
	now = now.UTC()
	end := now.Truncate(quotaForecastInterval)
	start := end.Add(-quotaForecastDiagnosticsLookback)
	// A policy change can write a second batch for one slot in the same scope.
	// Only the newest completed version of each slot contributes evidence.
	bySlot := make(map[time.Time]QuotaForecastRun)
	for _, r := range history {
		bucket := r.BucketAt.UTC()
		if cfg.ScopeID == "" || r.ScopeID != cfg.ScopeID || r.PolicyID == "" || r.ModelVersion != QuotaForecastModelVersion ||
			r.Observations == nil || bucket.Before(start) || bucket.After(end) || !r.AsOf.Truncate(quotaForecastInterval).Equal(bucket) ||
			r.GeneratedAt.Before(r.AsOf) || r.GeneratedAt.After(now) {
			continue
		}
		if prev, ok := bySlot[bucket]; !ok || r.GeneratedAt.After(prev.GeneratedAt) {
			bySlot[bucket] = r
		}
	}
	runs := make([]QuotaForecastRun, 0, len(bySlot))
	for at := start; !at.After(end); at = at.Add(quotaForecastInterval) {
		if r, ok := bySlot[at]; ok {
			runs = append(runs, r)
		}
	}
	var prev []QuotaForecastObservation
	if len(runs) > 0 {
		prev = runs[len(runs)-1].Observations
	}
	slots := int(quotaForecastDiagnosticsLookback/quotaForecastInterval) + 1
	return &QuotaForecastDiagnosticsBuilder{
		collector: NewQuotaForecastCollector(cfg, thresholds, autoPause, now, prev),
		runs:      runs,
		history:   QuotaForecastDiagnosticsHistory{StartAt: start, EndAt: end, ExpectedSlots: slots, RecordedSlots: len(runs), MissingSlots: slots - len(runs)},
	}
}

func (b *QuotaForecastDiagnosticsBuilder) Add(accounts []Account) {
	for i := range accounts {
		// Let the production collector decide membership, identity and limits.
		// Only read the raw fields from the exact row that was accepted.
		n := len(b.collector.rows)
		b.collector.Add(accounts[i : i+1])
		if len(b.collector.rows) == n {
			continue
		}
		o, extra := b.collector.rows[n], accounts[i].Extra
		b.rows = append(b.rows, QuotaForecastDiagnosticsAccount{
			AccountID:    o.AccountID,
			RawUpdatedAt: forecastDiagnosticScalar(extra, "codex_usage_updated_at"),
			FiveHour:     forecastDiagnosticWindow(extra, "5h", o.FiveHour, 5*time.Hour),
			SevenDay:     forecastDiagnosticWindow(extra, "7d", o.SevenDay, 7*24*time.Hour),
			Samples:      []QuotaForecastDiagnosticSample{},
		})
	}
}

func (b *QuotaForecastDiagnosticsBuilder) Build() *QuotaForecastDiagnostics {
	rows := make([]QuotaForecastDiagnosticsAccount, len(b.rows))
	copy(rows, b.rows)
	byID := make(map[int64]*QuotaForecastDiagnosticsAccount, len(rows))
	for i, o := range b.collector.Observations() {
		// Duplicate status and group intersection are final only after all pages.
		rows[i].Status, rows[i].NoCommonGroup = o.Status, o.NoCommonGroup
		byID[o.AccountID] = &rows[i]
	}
	newer := make(map[int64]*QuotaForecastObservation, len(rows))
	for _, r := range slices.Backward(b.runs) {
		for j := range r.Observations {
			o := &r.Observations[j]
			row := byID[o.AccountID]
			if row == nil || o.PlanKey != b.collector.settings.PlanKey {
				continue
			}
			next := newer[o.AccountID]
			if next == nil {
				next = &QuotaForecastObservation{}
			}
			row.FiveHour.Stats.record(o.FiveHour, next.FiveHour)
			row.SevenDay.Stats.record(o.SevenDay, next.SevenDay)
			newer[o.AccountID] = o
			if len(row.Samples) < quotaForecastDiagnosticsSamples {
				row.Samples = append(row.Samples, QuotaForecastDiagnosticSample{
					BucketAt: r.BucketAt.UTC(), AsOf: r.AsOf.UTC(), Status: forecastDiagnosticStatus(o.Status),
					FiveHour: forecastDiagnosticReading(o.FiveHour), SevenDay: forecastDiagnosticReading(o.SevenDay),
				})
			}
		}
	}
	for i := range rows {
		rows[i].FiveHour.historyCodes()
		rows[i].SevenDay.historyCodes()
	}
	return &QuotaForecastDiagnostics{GeneratedAt: b.collector.now, Settings: b.collector.settings, History: b.history, Accounts: rows}
}

// Do not stringify arbitrary JSON. Even an allowlisted key can hold a token,
// nested account data or an unbounded string after an import.
func forecastDiagnosticScalar(extra map[string]any, key string) QuotaForecastDiagnosticScalar {
	v, found := extra[key]
	var out QuotaForecastDiagnosticScalar
	switch x := v.(type) {
	case nil:
		out.Type = "null"
		if !found {
			out.Type = "missing"
		}
	case bool:
		out.Type = "boolean"
		s := strconv.FormatBool(x)
		out.Value = &s
	case string, json.Number, float64, float32, int, int64:
		out.Type = "number"
		if s, ok := v.(string); ok {
			out.Type = "string"
			if len(s) > 128 {
				return out
			}
			if strings.HasSuffix(key, "_at") {
				if t, err := parseTime(s); err == nil {
					value := t.Format(time.RFC3339Nano)
					out.Value = &value
				}
				return out
			}
		}
		if n, ok := resolveAccountExtraNumber(extra, key); ok && !math.IsNaN(n) && !math.IsInf(n, 0) {
			s := strconv.FormatFloat(n, 'g', -1, 64)
			out.Value = &s
		}
	default:
		switch reflect.TypeOf(v).Kind() {
		case reflect.Map, reflect.Struct:
			out.Type = "object"
		case reflect.Array, reflect.Slice:
			out.Type = "array"
		default:
			out.Type = "other"
		}
	}
	return out
}

func forecastDiagnosticStatus(s string) string {
	switch s {
	case "active", "blocked", "disabled", "expired", "duplicate", "identity_conflict", "unknown_block":
		return s
	}
	return "unknown"
}

func forecastDiagnosticReading(w QuotaForecastWindow) QuotaForecastDiagnosticReading {
	out := QuotaForecastDiagnosticReading{
		UsedPP: w.UsedPP, LimitPP: w.LimitPP, ObservedAt: w.ObservedAt, ResetAt: w.ResetAt,
		ResetAfterSeconds: w.ResetAfterSeconds, Issue: w.Issue,
	}
	switch out.Issue {
	case "", "invalid", "missing", "not_provided", "future", "pending_reset", "stale", "window_conflict":
	default:
		out.Issue = "invalid"
	}
	if out.UsedPP != nil && (math.IsNaN(*out.UsedPP) || math.IsInf(*out.UsedPP, 0)) {
		out.UsedPP, out.Issue = nil, "invalid"
	}
	if math.IsNaN(out.LimitPP) || math.IsInf(out.LimitPP, 0) {
		out.LimitPP, out.Issue = 0, "invalid"
	}
	return out
}

func forecastDiagnosticWindow(extra map[string]any, key string, w QuotaForecastWindow, duration time.Duration) QuotaForecastDiagnosticWindow {
	prefix := "codex_" + key + "_"
	out := QuotaForecastDiagnosticWindow{
		Raw: QuotaForecastDiagnosticRaw{
			UsedPercent:       forecastDiagnosticScalar(extra, prefix+"used_percent"),
			WindowMinutes:     forecastDiagnosticScalar(extra, prefix+"window_minutes"),
			ResetAt:           forecastDiagnosticScalar(extra, prefix+"reset_at"),
			ResetAfterSeconds: forecastDiagnosticScalar(extra, prefix+"reset_after_seconds"),
		},
		Current: forecastDiagnosticReading(w), Codes: []string{},
	}
	// Explain only the first rejected check in forecastWindow. An early
	// return leaves later fields nil even when they exist in the raw input.
	minutes, ok := resolveAccountExtraNumber(extra, prefix+"window_minutes")
	switch {
	case w.Issue == "":
	case w.Issue == "not_provided":
		out.Codes = append(out.Codes, "WINDOW_NOT_PROVIDED")
	case w.UsedPP == nil:
		if extra[prefix+"used_percent"] != nil {
			out.Codes = append(out.Codes, "USED_PERCENT_INVALID")
		}
	case extra[prefix+"window_minutes"] != nil && (!ok || minutes != duration.Minutes()):
		out.Codes = append(out.Codes, "WINDOW_MINUTES_INVALID")
	case w.Issue == "invalid" && extra[prefix+"reset_after_seconds"] != nil && w.ResetAfterSeconds == nil:
		out.Codes = append(out.Codes, "RESET_AFTER_INVALID")
	case w.ObservedAt == nil || w.Issue == "future":
		out.Codes = append(out.Codes, "UPDATED_AT_INVALID")
	case w.ResetAt == nil:
		out.Codes = append(out.Codes, "RESET_AT_MISSING")
	case !w.ResetAt.After(*w.ObservedAt) || w.ResetAt.Sub(*w.ObservedAt) > duration+5*time.Minute ||
		(w.ResetAfterSeconds != nil && math.Abs(w.ResetAt.Sub(*w.ObservedAt).Seconds()-float64(*w.ResetAfterSeconds)) > 300):
		out.Codes = append(out.Codes, "RESET_TIME_CONFLICT")
	}
	return out
}

// Compare adjacent persisted samples for this account. These are diagnostic
// counts, not engine coverage: membership, scheduling and wall time are not
// simulated. Several rejection signals can describe the same pair.
func (s *QuotaForecastDiagnosticStats) record(a, b QuotaForecastWindow) {
	s.Samples++
	if a.valid() {
		s.ValidSamples++
	}
	if a.ObservedAt != nil && b.ObservedAt != nil {
		gap := b.ObservedAt.Sub(*a.ObservedAt)
		if gap == 0 {
			s.RepeatObserved++
		} else if gap > 2*time.Hour {
			s.GapsOver2h++
		}
	}
	if a.ResetAt != nil && b.ResetAt != nil && b.ResetAt.Sub(*a.ResetAt).Abs() > 5*time.Minute {
		s.ResetShifts++
	}
	if a.UsedPP != nil && b.UsedPP != nil && *b.UsedPP < *a.UsedPP {
		s.UsageDecreases++
	}
	if _, ok := forecastDelta(a, b); ok {
		s.TrendPairs++
	}
}

func (w *QuotaForecastDiagnosticWindow) historyCodes() {
	s := w.Stats
	if s.RepeatObserved > 0 {
		w.Codes = append(w.Codes, "REPEATED_OBSERVATION")
	}
	if s.GapsOver2h > 0 {
		w.Codes = append(w.Codes, "OBSERVATION_GAP")
	}
	if s.ResetShifts > 0 {
		w.Codes = append(w.Codes, "RESET_SHIFT")
	}
	if s.UsageDecreases > 0 {
		w.Codes = append(w.Codes, "USAGE_DECREASE")
	}
	if s.ValidSamples == 0 {
		w.Codes = append(w.Codes, "NO_VALID_SAMPLES")
	} else if s.TrendPairs == 0 {
		w.Codes = append(w.Codes, "NO_TREND_PAIRS")
	}
}
