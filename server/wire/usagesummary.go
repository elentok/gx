package wire

import (
	"time"

	"github.com/elentok/gx/server/wire/limitburn"
	"github.com/elentok/gx/server/wire/spendlimit"
)

// Usage modes: limits once the limits store holds any window or a Spend limit
// is stored, else spending. The store never expires a window, so a window never
// takes the mode back; a cleared Spend limit can.
const (
	UsageModeLimits   = "limits"
	UsageModeSpending = "spending"
)

// UsageSpend is the spend block of the usage summary, in dollars. A *Short
// flag is set when the ledger starts after that window's start day, so the
// client writes "since <FirstDay>". FirstDay is omitted for an empty ledger.
type UsageSpend struct {
	Today            float64 `json:"today"`
	SinceSunday      float64 `json:"since_sunday"`
	SinceSundayShort bool    `json:"since_sunday_short,omitempty"`
	SinceFirst       float64 `json:"since_first"`
	SinceFirstShort  bool    `json:"since_first_short,omitempty"`
	FirstDay         string  `json:"first_day,omitempty"`
}

// UsageLimitWindow is a limit window as the menu shows it. Chip and Forecast
// are set on weekly limits only; Chip is absent until a full day of history
// exists.
type UsageLimitWindow struct {
	LimitWindow `tstype:",extends"`
	Chip        *limitburn.LimitBurnChip `json:"chip,omitempty"`
	Forecast    *limitburn.LimitForecast `json:"forecast,omitempty"`
}

// UsageLimits is the 5-hour and weekly window of one provider. ReadAt (epoch
// seconds) is how old the numbers are, and Failed is set while the last reading
// failed. Both are absent when there is no window or Spend limit.
type UsageLimits struct {
	FiveHour *UsageLimitWindow `json:"five_hour,omitempty"`
	SevenDay *UsageLimitWindow `json:"seven_day,omitempty"`
	ReadAt   int64             `json:"read_at,omitempty"`
	Failed   bool              `json:"failed,omitempty"`
}

// UsageSummary is the one read the web menu fetches. The spend block is always
// filled; the client picks the block to show by Mode. Codex is set only once
// the history holds a Codex sample. Reading is set while a reading runs.
type UsageSummary struct {
	Mode       string                 `json:"mode"`
	Limits     UsageLimits            `json:"limits"`
	Codex      *UsageLimits           `json:"codex,omitempty"`
	SpendLimit *spendlimit.SpendLimit `json:"spend_limit,omitempty"`
	Spend      UsageSpend             `json:"spend"`
	Reading    bool                   `json:"reading,omitempty"`
}

// UsageRefreshState is how a reading ended; skipped means no program.
type UsageRefreshState string

const (
	UsageRefreshStateOK      UsageRefreshState = "ok"
	UsageRefreshStateFailed  UsageRefreshState = "failed"
	UsageRefreshStateSkipped UsageRefreshState = "skipped"
)

// UsageRefreshProvider has windows only when State is ok.
type UsageRefreshProvider struct {
	State        UsageRefreshState `json:"state"`
	LimitsReport `tstype:",extends"`
	SpendLimit   *spendlimit.SpendLimit `json:"spend_limit,omitempty"`
}

// UsageRefreshResult has refusal fields only when no server was reached.
type UsageRefreshResult struct {
	Claude  UsageRefreshProvider `json:"claude"`
	Codex   UsageRefreshProvider `json:"codex"`
	Refused bool                 `json:"refused,omitempty"`
	Reason  string               `json:"reason,omitempty"`
	Message string               `json:"message,omitempty"`
}

// Refusal and WithRefusal let the limits CLI treat the result generically.
func (r UsageRefreshResult) Refusal() (bool, string, string) { return r.Refused, r.Reason, r.Message }
func (UsageRefreshResult) WithRefusal(reason, message string) UsageRefreshResult {
	return UsageRefreshResult{Refused: true, Reason: reason, Message: message}
}

// BudgetStatus is today's spend against the configured limits, in dollars. A
// zero limit means that limit is off. Shared by /v1/budget and the snapshot.
// BudgetPaused is the budget's hold on new starts; it is independent of the
// operator's queue pause.
type BudgetStatus struct {
	Day          string  `json:"day"`
	Total        float64 `json:"total"`
	SoftLimit    float64 `json:"soft_limit"`
	HardLimit    float64 `json:"hard_limit"`
	BudgetPaused bool    `json:"budget_paused"`
	HardLatched  bool    `json:"hard_latched"`
	// Override is today's total at the last override; zero means none today.
	// Limits count only spend beyond it.
	Override float64 `json:"override,omitempty"`
	// Projects is each project's share of Total.
	Projects map[string]float64 `json:"projects,omitempty"`
	// Roots is each root's ("project:epic") share of Total.
	Roots map[string]float64 `json:"roots,omitempty"`
}

// BudgetResult is the outcome of a budget write: the status after it, or a
// refusal.
type BudgetResult struct {
	Budget  *BudgetStatus `json:"budget,omitempty"`
	Refused bool          `json:"refused,omitempty"`
	Reason  string        `json:"reason,omitempty"`
	Message string        `json:"message,omitempty"`
}

// Refusal and WithRefusal let the limits CLI treat the result generically.
func (r BudgetResult) Refusal() (bool, string, string) { return r.Refused, r.Reason, r.Message }

// WithRefusal is a refused result, for callers that never reached the server.
func (BudgetResult) WithRefusal(reason, message string) BudgetResult {
	return BudgetResult{Refused: true, Reason: reason, Message: message}
}

// ReasonNothingLatched refuses an override when no limit is holding anything.
const ReasonNothingLatched = "nothing-latched"

// BudgetIncreaseRequest raises the live daily limits, in dollars. A nil field
// leaves that limit as it is.
type BudgetIncreaseRequest struct {
	Soft *float64 `json:"soft,omitempty"`
	Hard *float64 `json:"hard,omitempty"`
}

// ReasonNotAnIncrease refuses a limit that is off or not raised.
const ReasonNotAnIncrease = "not-an-increase"

// UsageOverrideResult is the outcome of lifting the usage gate: the windows
// lifted and when the lift ends, or a refusal.
type UsageOverrideResult struct {
	Windows []string  `json:"windows,omitempty"`
	Until   time.Time `json:"until,omitzero"`
	// Spend is set when the call lifted the spend hold; SpendUntil is its reset
	// time, unset when the limit has none.
	Spend      bool      `json:"spend,omitempty"`
	SpendUntil time.Time `json:"spend_until,omitzero"`
	Refused    bool      `json:"refused,omitempty"`
	Reason     string    `json:"reason,omitempty"`
	Message    string    `json:"message,omitempty"`
}

// Refusal and WithRefusal let the limits CLI treat the result generically.
func (r UsageOverrideResult) Refusal() (bool, string, string) {
	return r.Refused, r.Reason, r.Message
}

// WithRefusal is a refused result, for callers that never reached the server.
func (UsageOverrideResult) WithRefusal(reason, message string) UsageOverrideResult {
	return UsageOverrideResult{Refused: true, Reason: reason, Message: message}
}

// ReasonNotGated refuses a usage override when no window is gating.
const ReasonNotGated = "not-gated"

// UsageOverrideRequest names the harness whose gate to lift; empty means the
// Default harness.
type UsageOverrideRequest struct {
	Harness string `json:"harness,omitempty"`
}
