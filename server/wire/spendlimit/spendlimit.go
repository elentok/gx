// Package spendlimit is the wire shape of the Spend limit block of the usage
// summary. It imports nothing from server.
package spendlimit

// SpendPeriod is how often a Spend limit resets.
type SpendPeriod string

const (
	SpendPeriodDaily   SpendPeriod = "daily"
	SpendPeriodWeekly  SpendPeriod = "weekly"
	SpendPeriodMonthly SpendPeriod = "monthly"
)

// SpendLimit is the Spend limit a gateway machine's `/usage` printed: what is
// spent against what the gateway allows. It is separate from gx's own spend
// estimate.
type SpendLimit struct {
	Used  float64 `json:"used"`
	Limit float64 `json:"limit"`
	// Symbol prints right in front of an amount: a 3-letter code keeps its
	// trailing space.
	Symbol  string `json:"symbol"`
	Percent int    `json:"percent"`
	// Period is omitted when the line names none.
	Period SpendPeriod `json:"period,omitempty"`
	// ResetsAt is epoch seconds, omitted when unknown.
	ResetsAt   int64 `json:"resets_at,omitempty"`
	ReceivedAt int64 `json:"received_at"`
	// PeriodKey changes with each new period; the server sets it.
	PeriodKey int `json:"period_key"`
	// Reached is used >= limit. Waiting is set once the reset time has passed
	// with no new reading, and then Reached is not.
	Reached bool `json:"reached,omitempty"`
	Waiting bool `json:"waiting,omitempty"`
	// Overridden is set while an override covers a reached limit.
	Overridden bool `json:"overridden,omitempty"`
	// Warning is set when less than the warn-below setting is left.
	Warning bool `json:"warning,omitempty"`
}
