// Package statsspend is the wire shape of the Spend page read.
package statsspend

import "time"

// Spend is everything the Spend page draws. Dollars are estimates for all
// projects. Group is the filter that was applied, empty for none.
type Spend struct {
	Group string `json:"group,omitempty"`
	// Split says what bars and legend are keyed by: SplitGroup or SplitStep.
	Split string `json:"split"`
	// StepKey is the step filter that was applied (a key, never a label).
	StepKey string `json:"step_key,omitempty"`
	// Entries are the key and label of every entry of the split that spent in a
	// shown window, unfiltered. Bar.Groups is keyed by Entry.Key.
	Entries []Entry `json:"entries"`
	// Steps are the key and label of every step that spent in a shown window,
	// under either split: the step picker and the filter notes read them.
	Steps   []Entry  `json:"steps"`
	Windows []Window `json:"windows"`
	// Lines say why a harness shows no window or only one.
	Lines []Line `json:"lines"`
	// Coverage is per local day, from the earliest shown window start to today.
	Coverage []DayCoverage `json:"coverage"`
	// Groups are every group that spent in a shown window, unfiltered.
	Groups []string `json:"groups"`
	// Error is a custom range the page cannot draw (too long, To before From,
	// To after today): shown inline, with no windows.
	Error string `json:"error,omitempty"`
	// Sessions is the read of one bar: only set when the request names a bar.
	Sessions *Sessions `json:"sessions,omitempty"`
}

// Sessions are the sessions behind one bar: the bar range, its filtered
// dollars, the session count and one row per session. The rows add up to
// Dollars.
type Sessions struct {
	Start   time.Time      `json:"start"`
	End     time.Time      `json:"end"`
	Dollars float64        `json:"dollars"`
	Count   int            `json:"count"`
	Rows    []SpendSession `json:"rows"`
}

// SpendSession is one row: a session id (empty for the Unknown sessions row) with
// its name, link target (empty when none), Agent group, dollars in the bar and
// latest record time (zero when no record has a time). The web does the sort.
type SpendSession struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Link    string        `json:"link"`
	Group   string        `json:"group"`
	Dollars float64       `json:"dollars"`
	Latest  time.Time     `json:"latest"`
	Steps   []SessionStep `json:"steps"`
}

// SessionStep is the dollars a session spent in one step.
type SessionStep struct {
	Key     string  `json:"key"`
	Label   string  `json:"label"`
	Dollars float64 `json:"dollars"`
}

// The two splits of bars and legend.
const (
	SplitGroup = "group"
	SplitStep  = "step"
)

// Entry is one legend entry: a stable Key (the filter value) and its Label.
type Entry struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// Line is one explanatory line, filed under the harness whose Key it carries.
type Line struct {
	Harness string `json:"harness"`
	Text    string `json:"text"`
}

// Window is one limit window: Claude 5-hour or weekly, Codex weekly or 5-hour.
// A window that is not open has no bars and no limit line.
type Window struct {
	Harness string    `json:"harness"`
	LimitID string    `json:"limit_id"`
	Start   time.Time `json:"start"`
	End     time.Time `json:"end"`
	Open    bool      `json:"open"`
	// Percent is the latest limit reading.
	Percent float64 `json:"percent"`
	// Total is the filtered spend inside the window.
	Total float64 `json:"total"`
	// BarMinutes is 15 for a 5-hour window and 60 for a weekly one.
	BarMinutes int   `json:"bar_minutes"`
	Bars       []Bar `json:"bars"`

	// Limit samples: never filtered by group.
	GapMark    bool        `json:"gap_mark"`
	Segments   []Segment   `json:"segments"`
	Outages    []Outage    `json:"outages"`
	ResetEarly []time.Time `json:"reset_early"`
	// ShowDollars is set when Dollars (spend per limit point) has a value.
	ShowDollars bool    `json:"show_dollars"`
	Dollars     float64 `json:"dollars"`

	// HasPrevious and HasNext say whether a step back or forward from this
	// window lands on a window. Previous is off at the first spend day, Next on
	// the current window.
	HasPrevious bool `json:"has_previous"`
	HasNext     bool `json:"has_next"`
	// PreviousStart and NextStart are the start (unix seconds) of the windows
	// a step lands on: the value of a step "<limit id>@<start>". 0 when none.
	PreviousStart int64 `json:"previous_start"`
	NextStart     int64 `json:"next_start"`
	// NoReading marks a past window with no limit reading: no line and no
	// Dollars.
	NoReading bool `json:"no_reading"`

	// Gateway periods only. Gateway is the flag; the rest are the stored
	// limit's numbers (Used, Limit and SampleAt only on the current period).
	Gateway       bool      `json:"gateway,omitempty"`
	GatewayUsed   float64   `json:"gateway_used,omitempty"`
	GatewayLimit  float64   `json:"gateway_limit,omitempty"`
	GatewaySymbol string    `json:"gateway_symbol,omitempty"`
	GatewayPeriod string    `json:"gateway_period,omitempty"`
	SampleAt      time.Time `json:"sample_at,omitzero"`
	// NoGatewayReading marks a period with no sample: no amount, no share.
	NoGatewayReading bool `json:"no_gateway_reading,omitempty"`
	// The share span is [SpanStart, SpanEnd). GxTotal is the Claude spend of
	// every Agent group over it, whatever Group says. GatewayEarly says an
	// early reset moved SpanStart (the share is "about"). AtLeast marks a
	// coverage gap inside the span. HasShare is false when no share can be
	// told; Share is a whole percent of GxTotal over GatewayUsed.
	SpanStart    time.Time `json:"span_start,omitzero"`
	SpanEnd      time.Time `json:"span_end,omitzero"`
	GxTotal      float64   `json:"gx_total,omitempty"`
	GatewayEarly bool      `json:"gateway_early,omitempty"`
	HasShare     bool      `json:"has_share,omitempty"`
	Share        int       `json:"share,omitempty"`

	// Custom range results only. BarMinutes is 15, 60 or 1440. Now is set when
	// the range ends today. AtLeast marks a total with a coverage gap, and
	// GapLine names it. Empty is the "No <harness> spend in this range" text.
	Now     bool   `json:"now,omitempty"`
	AtLeast bool   `json:"at_least,omitempty"`
	GapLine string `json:"gap_line,omitempty"`
	Empty   string `json:"empty,omitempty"`

	// UsualBar is the median of the filtered, non-empty, non-partial bars. 0
	// when the window has too few bars to judge spikes.
	UsualBar float64 `json:"usual_bar,omitempty"`
}

// Bar is the filtered spend of one clock-aligned slot starting at At. The
// first bar may start before the window.
type Bar struct {
	At      time.Time `json:"at"`
	Dollars float64   `json:"dollars"`
	// Partial is the last bar of a range that ends today: spend up to now.
	Partial bool `json:"partial,omitempty"`
	// Spike marks a bar far above the window's usual bars. Never set on a
	// Partial bar.
	Spike bool `json:"spike,omitempty"`
	// Groups splits Dollars by entry key (an Agent group, or a step key under
	// the step split); only entries that spent are keys.
	Groups map[string]float64 `json:"groups"`
}

// Point is one limit reading.
type Point struct {
	At      time.Time `json:"at"`
	Percent float64   `json:"percent"`
}

// Segment is a step line between breaks: it rises at each point and runs to End.
type Segment struct {
	Points []Point   `json:"points"`
	End    time.Time `json:"end"`
}

// Outage is a "No limit reading" band.
type Outage struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
}

// DayCoverage is the coverage of one local day: observed, partial or
// unavailable.
type DayCoverage struct {
	Day    string `json:"day"`
	Claude string `json:"claude"`
	Codex  string `json:"codex"`
}
