package service

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Keep this in sync with openAIPlanTypeKey in frontend/src/utils/planType.ts.
func NormalizeQuotaForecastPlan(value string) string {
	key := strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, value)
	if key == "chatgptpro" {
		return "pro"
	}
	return key
}

const forecastEpsilon = 1e-6

// QuotaForecastCollector retains no original account objects across pages.
// Upstream identity pairs exist only for conflict detection during collection.
type QuotaForecastCollector struct {
	settings     QuotaForecastSettings
	ctx          context.Context
	now          time.Time
	thresholds   map[string]int
	globalLimit  float64
	previous     map[int64]QuotaForecastObservation
	seen         map[int64]bool
	members      map[[2]string]int
	groupIDs     [][]int64
	unknownPlans int
	rows         []QuotaForecastObservation
}

func NewQuotaForecastCollector(settings QuotaForecastSettings, thresholds map[string]int, autoPause OpsOpenAIAccountQuotaAutoPauseSettings, now time.Time, previous []QuotaForecastObservation) *QuotaForecastCollector {
	ctx := withOpenAIQuotaAutoPauseSettings(context.Background(), autoPause)
	_, globalLimit := forecastLimits(ctx, &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth}, thresholds)
	settings.PlanKey = NormalizeQuotaForecastPlan(settings.PlanKey)
	c := &QuotaForecastCollector{
		settings:    settings,
		ctx:         ctx,
		now:         now.UTC(),
		thresholds:  thresholds,
		globalLimit: globalLimit,
		previous:    make(map[int64]QuotaForecastObservation, len(previous)),
		seen:        map[int64]bool{},
		members:     map[[2]string]int{},
		rows:        []QuotaForecastObservation{},
	}
	for _, p := range previous {
		c.previous[p.AccountID] = p
	}
	return c
}

func BuildQuotaForecastObservations(accounts []Account, settings QuotaForecastSettings, thresholds map[string]int, autoPause OpsOpenAIAccountQuotaAutoPauseSettings, now time.Time, previous []QuotaForecastObservation) []QuotaForecastObservation {
	c := NewQuotaForecastCollector(settings, thresholds, autoPause, now, previous)
	c.Add(accounts)
	return c.Observations()
}

func (c *QuotaForecastCollector) Add(accounts []Account) {
	for i := range accounts {
		a := &accounts[i]
		if a.ID <= 0 || !a.IsOpenAIOAuth() || a.IsShadow() || a.QuotaDimensionOrDefault() != QuotaDimensionGlobal || c.seen[a.ID] {
			continue
		}
		if c.settings.GroupID != nil && !slices.Contains(a.GroupIDs, *c.settings.GroupID) {
			continue
		}
		c.seen[a.ID] = true
		plan := NormalizeQuotaForecastPlan(a.GetCredential("plan_type"))
		switch plan {
		case "free", "go", "plus", "prolite", "pro", "promax", "team", "selfservebusinessusagebased",
			"selfservebusinessprolite", "business", "enterprise", "ent26", "enterprisecbpusagebased",
			"enterprisecbpautomation", "edu", "eduplus", "edupro":
			if plan != c.settings.PlanKey {
				continue
			}
		default:
			c.unknownPlans++
			continue
		}
		o := c.build(a, plan)
		key := [2]string{strings.TrimSpace(a.GetChatGPTAccountID()), strings.TrimSpace(a.GetCredential("chatgpt_user_id"))}
		if key[0] != "" && key[1] != "" {
			if j, ok := c.members[key]; ok {
				c.rows[j].Status = "duplicate"
				o.Status = "duplicate"
			} else {
				c.members[key] = len(c.rows)
			}
		}
		if c.settings.GroupID == nil {
			c.groupIDs = append(c.groupIDs, slices.Clone(a.GroupIDs))
		}
		c.rows = append(c.rows, o)
	}
}

func (c *QuotaForecastCollector) UnknownPlanCount() int { return c.unknownPlans }

func (c *QuotaForecastCollector) Observations() []QuotaForecastObservation {
	if c.settings.GroupID != nil {
		return c.rows
	}
	// A duplicate discovered on a later page can invalidate a prior row.
	// Intersect only after collection and only for current or recoverable supply.
	var common map[int64]bool
	grouped := false
	for i, o := range c.rows {
		if !o.enabled() || (o.Status == "blocked" && (o.ResumeAt == nil ||
			(o.EndAt != nil && !o.ResumeAt.Before(*o.EndAt)))) {
			continue
		}
		groups := c.groupIDs[i]
		grouped = grouped || len(groups) > 0
		if common == nil {
			common = make(map[int64]bool, len(groups))
			for _, id := range groups {
				common[id] = true
			}
		} else {
			for id := range common {
				if !slices.Contains(groups, id) {
					delete(common, id)
				}
			}
		}
	}
	for i := range c.rows {
		c.rows[i].NoCommonGroup = grouped && len(common) == 0
	}
	return c.rows
}

func forecastLimits(ctx context.Context, a *Account, thresholds map[string]int) (float64, float64) {
	limit := 100.0
	if t, ok := resolveEffectiveAccountSchedulingThreshold(a, thresholds, PlatformOpenAI); ok && t > 0 {
		limit = min(limit, float64(t))
	}
	five, week := limit, limit
	pause5, pause7 := resolveOpenAIQuotaAutoPauseThresholds(ctx, a)
	if pause5 > 0 && !resolveAccountExtraBool(a.Extra, "auto_pause_5h_disabled") {
		five = min(five, pause5*100)
	}
	if pause7 > 0 && !resolveAccountExtraBool(a.Extra, "auto_pause_7d_disabled") {
		week = min(week, pause7*100)
	}
	if cfg := ResolveOpenAIAutoResetCreditConfig(a); cfg.Enabled {
		if !cfg.Disabled5h {
			five = min(five, cfg.Threshold5h*100)
		}
		if !cfg.Disabled7d {
			week = min(week, cfg.Threshold7d*100)
		}
	}
	return five, week
}

func forecastUTC(t time.Time) *time.Time { u := t.UTC(); return &u }

func (c *QuotaForecastCollector) build(a *Account, plan string) QuotaForecastObservation {
	o := QuotaForecastObservation{AccountID: a.ID, PlanKey: plan, Shared: len(a.GroupIDs) > 1, Status: "active", GlobalLimitPP: c.globalLimit}
	if t, err := parseTime(a.GetExtraString("codex_usage_updated_at")); err == nil && !t.IsZero() {
		o.ObservedAt = forecastUTC(t)
	}
	prev := c.previous[a.ID]
	if prev.PlanKey != plan || prev.Status == "identity_conflict" || prev.Status == "duplicate" {
		prev = QuotaForecastObservation{}
	}
	five, week := forecastLimits(c.ctx, a, c.thresholds)
	o.FiveHour = forecastWindow(a.Extra, "5h", five, c.now, o.ObservedAt, prev.FiveHour)
	o.SevenDay = forecastWindow(a.Extra, "7d", week, c.now, o.ObservedAt, prev.SevenDay)
	if t, err := parseTime(a.GetCredential("subscription_expires_at")); err == nil {
		o.EndAt = forecastUTC(t)
	}
	if a.AutoPauseOnExpired && a.ExpiresAt != nil && (o.EndAt == nil || a.ExpiresAt.Before(*o.EndAt)) {
		o.EndAt = forecastUTC(*a.ExpiresAt)
	}
	for _, t := range []*time.Time{a.RateLimitResetAt, a.OverloadUntil, a.TempUnschedulableUntil} {
		if t != nil && t.After(c.now) && (o.ResumeAt == nil || t.After(*o.ResumeAt)) {
			o.ResumeAt = forecastUTC(*t)
		}
	}
	f := o.FiveHour
	atLimit := f.UsedPP != nil && *f.UsedPP >= f.LimitPP-forecastEpsilon
	if atLimit && f.ResetAt != nil && f.ResetAt.After(c.now) && (f.Issue == "" || f.Issue == "stale") && (o.ResumeAt == nil || f.ResetAt.After(*o.ResumeAt)) {
		o.ResumeAt = f.ResetAt
	}
	switch {
	case !openAICodexSnapshotIdentityTrusted(a):
		o.Status = "identity_conflict"
	case !a.IsActive() || !a.Schedulable:
		o.Status = "disabled"
	case o.EndAt != nil && !c.now.Before(*o.EndAt):
		o.Status = "expired"
	case atLimit && f.Issue != "" && (f.Issue != "stale" || f.ResetAt == nil):
		o.Status = "unknown_block"
	case o.ResumeAt != nil:
		o.Status = "blocked"
	}
	return o
}

// Some snapshots contain a zero-length short window with a zero countdown.
// This provides no short-window balance. A real 300-minute window at 0% still
// carries a usable reading and must go through normal validation.
func forecastShortWindowNotProvided(extra map[string]any, now time.Time, observed *time.Time) bool {
	if observed == nil || observed.IsZero() || observed.After(now) {
		return false
	}
	for _, key := range []string{"codex_5h_used_percent", "codex_5h_window_minutes", "codex_5h_reset_after_seconds"} {
		// Require explicit numeric zeros, without the legacy string coercion.
		if _, isString := extra[key].(string); isString {
			return false
		}
		if v, ok := resolveAccountExtraNumber(extra, key); !ok || v != 0 {
			return false
		}
	}
	raw, exists := extra["codex_5h_reset_at"]
	if !exists {
		return true
	}
	s, ok := raw.(string)
	if !ok {
		return false
	}
	reset, err := parseTime(s)
	return err == nil && reset.Equal(*observed)
}

// An unchanged absolute reset and countdown with only the shared clock advancing
// is not a new observation. Validate the countdown against the confirmed clock.
func forecastWindow(extra map[string]any, key string, limit float64, now time.Time, observed *time.Time, prev QuotaForecastWindow) QuotaForecastWindow {
	duration, maxAge := 168*time.Hour, 2*time.Hour
	if key == "5h" {
		duration, maxAge = 5*time.Hour, 30*time.Minute
	}
	prefix := "codex_" + key + "_"
	w := QuotaForecastWindow{LimitPP: limit, ObservedAt: observed, FirstSeenAt: &now}
	used, ok := resolveAccountExtraNumber(extra, prefix+"used_percent")
	if !ok || !(used >= 0 && used <= 100) {
		w.Issue = "invalid"
		if extra[prefix+"used_percent"] == nil {
			w.Issue = "missing"
		}
		return w
	}
	if key == "5h" && used == 0 && forecastShortWindowNotProvided(extra, now, observed) {
		w.Issue = "not_provided"
		return w
	}
	w.UsedPP = &used
	if v, exists := extra[prefix+"window_minutes"]; exists && v != nil {
		if n, ok := resolveAccountExtraNumber(extra, prefix+"window_minutes"); !ok || n != duration.Minutes() {
			w.Issue = "invalid"
			return w
		}
	}
	if extra[prefix+"reset_after_seconds"] != nil {
		seconds, ok := resolveAccountExtraNumber(extra, prefix+"reset_after_seconds")
		if !ok || !(seconds >= 0 && seconds <= duration.Seconds()+300) || math.Trunc(seconds) != seconds {
			w.Issue = "invalid"
			return w
		}
		n := int(seconds)
		w.ResetAfterSeconds = &n
	}
	if t, ok := openAICodexWindowResetAt(extra, key); ok {
		w.ResetAt = forecastUTC(t)
	}
	if observed == nil || observed.After(now.Add(2*time.Minute)) {
		w.Issue = "invalid"
		w.ObservedAt = nil
		return w
	}
	if w.ResetAt == nil {
		w.Issue = "missing"
		return w
	}
	if prev.ObservedAt != nil && prev.UsedPP != nil && prev.ResetAt != nil && prev.Issue != "invalid" && prev.Issue != "missing" {
		sameCountdown := (prev.ResetAfterSeconds == nil && w.ResetAfterSeconds == nil) || (prev.ResetAfterSeconds != nil && w.ResetAfterSeconds != nil && *w.ResetAfterSeconds == *prev.ResetAfterSeconds)
		same := *prev.UsedPP == used && sameCountdown && (w.ResetAt.Equal(*prev.ResetAt) || extra[prefix+"reset_at"] == nil)
		switch {
		case observed.Before(*prev.ObservedAt):
			w = prev
			w.LimitPP = limit
		case observed.Equal(*prev.ObservedAt) && !same:
			w.Issue = "window_conflict"
			return w
		case same:
			w = prev
			w.LimitPP = limit
		}
		if w.Issue == "window_conflict" {
			return w
		}
	}
	w.Issue = ""
	switch {
	case w.ObservedAt.After(now):
		w.Issue = "future"
	case !w.ResetAt.After(*w.ObservedAt) || w.ResetAt.Sub(*w.ObservedAt) > duration+5*time.Minute:
		w.Issue = "invalid"
	case w.ResetAfterSeconds != nil && math.Abs(w.ResetAt.Sub(*w.ObservedAt).Seconds()-float64(*w.ResetAfterSeconds)) > 300:
		w.Issue = "window_conflict"
	case !now.Before(*w.ResetAt):
		w.Issue = "pending_reset"
	case now.Sub(*w.ObservedAt) > maxAge:
		w.Issue = "stale"
	}
	return w
}

func (w QuotaForecastWindow) valid() bool {
	return w.Issue == "" && w.UsedPP != nil && w.ObservedAt != nil && w.ResetAt != nil
}

func (w QuotaForecastWindow) remaining() float64 {
	if !w.valid() {
		return 0
	}
	return math.Max(0, w.LimitPP-*w.UsedPP)
}
