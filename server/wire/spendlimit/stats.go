package spendlimit

// StatsSpendDay is one local day of spend. NoData marks a day before the first
// sample in the current currency.
type StatsSpendDay struct {
	Date   string  `json:"date"`
	Amount float64 `json:"amount"`
	NoData bool    `json:"no_data"`
}

// StatsSpendSample is one reading of the current period, as gx saw it.
type StatsSpendSample struct {
	ReceivedAt int64   `json:"received_at"`
	Used       float64 `json:"used"`
}

// StatsSpend is the claude_spend block of the stats response. It covers the
// whole account. History fields are always set; Limit, Forecast, Samples,
// AxisStart and AxisEnd only while a Spend limit is stored.
type StatsSpend struct {
	HasSamples bool `json:"has_samples"`
	// Currency is the symbol of the newest sample, empty with none.
	Currency string          `json:"currency"`
	Days     []StatsSpendDay `json:"days"`
	// Sum and Average cover the days with data. StartDay is set only when the
	// range starts before the data.
	Sum      float64 `json:"sum"`
	Average  float64 `json:"average"`
	StartDay string  `json:"start_day,omitempty"`
	// WeekAverage is the average daily amount over the last full days, up to 7,
	// today left out; absent below 3 full days.
	WeekAverage *float64           `json:"week_average,omitempty"`
	Limit       *SpendLimit        `json:"limit,omitempty"`
	Forecast    *SpendForecast     `json:"forecast,omitempty"`
	Samples     []StatsSpendSample `json:"samples,omitempty"`
	// AxisStart and AxisEnd are epoch seconds. AxisEnd is the reset time, set
	// only with both a period and a reset time.
	AxisStart int64 `json:"axis_start,omitempty"`
	AxisEnd   int64 `json:"axis_end,omitempty"`
}
