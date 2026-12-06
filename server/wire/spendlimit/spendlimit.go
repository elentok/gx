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
}
