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
	// Chip is absent until yesterday is a full local day of history.
	Chip     *SpendChip     `json:"chip,omitempty"`
	Forecast *SpendForecast `json:"forecast,omitempty"`
}

// ChipDirection is how today so far compares with yesterday. The values match
// limitburn.LimitChipDirection.
type ChipDirection string

const (
	ChipDirectionUp    ChipDirection = "up"
	ChipDirectionDown  ChipDirection = "down"
	ChipDirectionEqual ChipDirection = "equal"
)

// SpendChip compares today's spend so far with yesterday's, in money rounded to
// cents.
type SpendChip struct {
	Today     float64       `json:"today"`
	Yesterday float64       `json:"yesterday"`
	Direction ChipDirection `json:"direction"`
}

// ForecastStatus says which forecast line a row shows. The values match
// limitburn.LimitForecastStatus.
type ForecastStatus string

const (
	ForecastStatusNone      ForecastStatus = "none"
	ForecastStatusNeedsData ForecastStatus = "needs_data"
	ForecastStatusProjected ForecastStatus = "projected"
)

// SpendForecast has the JSON names of limitburn.LimitForecast. Pace is money per
// day, AtReset a whole percent of the limit, RunsOutAt epoch seconds set only
// when the forecast passes the limit.
type SpendForecast struct {
	Status    ForecastStatus `json:"status"`
	Pace      float64        `json:"pace"`
	AtReset   int            `json:"at_reset"`
	RunsOutAt int64          `json:"runs_out_at,omitempty"`
}
