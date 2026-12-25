package service

import "time"

type QuotaForecastSettings struct {
	Mode              string    `json:"mode"`
	GroupID           *int64    `json:"group_id"`
	PlanKey           string    `json:"plan_key"`
	LeadHours         float64   `json:"lead_hours"`
	SafetyPercent     float64   `json:"safety_percent"`
	NewAccountLimitPP float64   `json:"new_account_limit_pp"`
	ScopeID           string    `json:"scope_id"`
	PolicyID          string    `json:"policy_id"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type QuotaForecastRun struct {
	ScopeID, PolicyID           string
	BucketAt, AsOf, GeneratedAt time.Time
	ModelVersion                int
	Observations                []QuotaForecastObservation
	Report                      *QuotaForecastReport
}

// Only this projection of the account can be stored in the forecast history.
// The gateway writes a shared observation time, so windows confirm independently.
type QuotaForecastObservation struct {
	AccountID     int64               `json:"account_id"`
	PlanKey       string              `json:"plan_key"`
	Shared        bool                `json:"shared"`
	NoCommonGroup bool                `json:"no_common_group,omitempty"`
	Status        string              `json:"status"`
	ObservedAt    *time.Time          `json:"observed_at"`
	EndAt         *time.Time          `json:"end_at"`
	ResumeAt      *time.Time          `json:"resume_at"`
	FiveHour      QuotaForecastWindow `json:"five_hour"`
	SevenDay      QuotaForecastWindow `json:"seven_day"`
	GlobalLimitPP float64             `json:"global_limit_pp"`
}

type QuotaForecastWindow struct {
	UsedPP            *float64   `json:"used_pp"`
	LimitPP           float64    `json:"limit_pp"`
	ResetAt           *time.Time `json:"reset_at"`
	ResetAfterSeconds *int       `json:"reset_after_seconds"`
	ObservedAt        *time.Time `json:"observed_at"`
	FirstSeenAt       *time.Time `json:"first_seen_at"`
	Issue             string     `json:"issue,omitempty"`
}

type QuotaForecastReport struct {
	State           string                 `json:"state"`
	Mode            string                 `json:"mode"`
	ScopeID         string                 `json:"scope_id"`
	PolicyID        string                 `json:"policy_id"`
	BucketAt        time.Time              `json:"bucket_at"`
	AsOf            time.Time              `json:"as_of"`
	GeneratedAt     time.Time              `json:"generated_at"`
	ValidUntil      time.Time              `json:"valid_until"`
	Scope           QuotaForecastScope     `json:"scope"`
	Quality         QuotaForecastQuality   `json:"quality"`
	Supply          QuotaForecastSupply    `json:"supply"`
	DemandPPPerHour QuotaForecastRates     `json:"demand_pp_per_hour"`
	Base            QuotaForecastScenario  `json:"base"`
	Buffered        QuotaForecastScenario  `json:"buffered"`
	Decision        QuotaForecastDecision  `json:"decision"`
	ShortRisk       bool                   `json:"short_risk"`
	BlockedRisk     bool                   `json:"blocked_risk"`
	Timeline        []QuotaForecastHour    `json:"timeline,omitempty"`
	Gaps            []QuotaForecastGap     `json:"gaps,omitempty"`
	Accounts        []QuotaForecastAccount `json:"accounts,omitempty"`
}

type QuotaForecastScope struct {
	GroupID          *int64 `json:"group_id"`
	PlanKey          string `json:"plan_key"`
	AccountCount     int    `json:"account_count"`
	SharedCount      int    `json:"shared_count"`
	UnknownPlanCount int    `json:"unknown_plan_count"`
}

type QuotaForecastQuality struct {
	Confidence        string     `json:"confidence"`
	Coverage24h       *float64   `json:"coverage_24h"`
	SnapshotCoverage  *float64   `json:"snapshot_coverage"`
	UnknownCount      int        `json:"unknown_count"`
	StaleCount        int        `json:"stale_count"`
	ShortUnknownCount int        `json:"short_unknown_count"`
	ValidHours6       int        `json:"valid_hours_6"`
	ValidHours24      int        `json:"valid_hours_24"`
	LastObservedAt    *time.Time `json:"last_observed_at"`
}

type QuotaForecastSupply struct {
	AvailablePP       float64 `json:"available_pp"`
	PendingPP         float64 `json:"pending_pp"`
	AvailableCount    int     `json:"available_count"`
	Resets24h         int     `json:"resets_24h"`
	NoSupply          bool    `json:"no_supply"`
	NewAccountLimitPP float64 `json:"new_account_limit_pp"`
}

type QuotaForecastRates struct {
	H6   *float64 `json:"h6"`
	H24  *float64 `json:"h24"`
	H72  *float64 `json:"h72"`
	H168 *float64 `json:"h168"`
}

type QuotaForecastScenario struct {
	FirstGapAt          *time.Time `json:"first_gap_at"`
	UnservedPP          float64    `json:"unserved_pp"`
	LongestGapHours     float64    `json:"longest_gap_hours"`
	RecommendedAccounts *int       `json:"recommended_accounts"`
}

type QuotaForecastDecision struct {
	Action              string     `json:"action"`
	RecommendedAccounts *int       `json:"recommended_accounts"`
	MinAccounts         *int       `json:"min_accounts,omitempty"`
	MaxAccounts         *int       `json:"max_accounts,omitempty"`
	OrderBy             *time.Time `json:"order_by"`
	PreArrivalGapPP     float64    `json:"pre_arrival_gap_pp"`
	ReasonCodes         []string   `json:"reason_codes"`
}

type QuotaForecastHour struct {
	StartAt           time.Time `json:"start_at"`
	EndAt             time.Time `json:"end_at"`
	BaseDemandPP      float64   `json:"base_demand_pp"`
	BufferedDemandPP  float64   `json:"buffered_demand_pp"`
	BaseBalancePP     float64   `json:"base_balance_pp"`
	BufferedBalancePP float64   `json:"buffered_balance_pp"`
	BaseGapPP         float64   `json:"base_gap_pp"`
	BufferedGapPP     float64   `json:"buffered_gap_pp"`
	PendingPP         float64   `json:"pending_pp"`
	ResetCount        int       `json:"reset_count"`
	ExpiryCount       int       `json:"expiry_count"`
}

type QuotaForecastGap struct {
	Scenario   string    `json:"scenario"`
	Reason     string    `json:"reason"`
	StartAt    time.Time `json:"start_at"`
	EndAt      time.Time `json:"end_at"`
	UnservedPP float64   `json:"unserved_pp"`
}

type QuotaForecastAccount struct {
	AccountID        int64               `json:"account_id"`
	Shared           bool                `json:"shared"`
	Status           string              `json:"status"`
	ObservedAt       *time.Time          `json:"observed_at"`
	ResumeAt         *time.Time          `json:"resume_at"`
	EndAt            *time.Time          `json:"end_at"`
	FiveHour         QuotaForecastWindow `json:"five_hour"`
	SevenDay         QuotaForecastWindow `json:"seven_day"`
	RemainingPP      *float64            `json:"remaining_pp"`
	DailyBudgetPP    *float64            `json:"daily_budget_pp"`
	EstimatedLimitAt *time.Time          `json:"estimated_limit_at"`
	Outlook          string              `json:"outlook"`
	ShortLimitAt     *time.Time          `json:"short_limit_at"`
}
