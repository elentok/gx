// Package statsspend is the wire shape of the Spend page read.
package statsspend

import "time"

// Spend is everything the Spend page draws. Dollars are estimates for all
// projects. Group is the filter that was applied, empty for none.
type Spend struct {
	Group   string   `json:"group,omitempty"`
	Windows []Window `json:"windows"`
	// Lines say why a harness shows no window or only one.
	Lines []string `json:"lines"`
	// Coverage is per local day, from the earliest shown window start to today.
	Coverage []DayCoverage `json:"coverage"`
	// Groups are every group that spent in a shown window, unfiltered.
	Groups []string `json:"groups"`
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
}

// Bar is the filtered spend of one clock-aligned slot starting at At. The
// first bar may start before the window.
type Bar struct {
	At      time.Time `json:"at"`
	Dollars float64   `json:"dollars"`
	// Groups splits Dollars by Agent group; only groups that spent are keys.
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
