// Package claudeusage is the corrected, recovered local Claude usage of the
// Stats response.
package claudeusage

// Coverage states of one local day.
const (
	CoverageObserved    = "observed"
	CoveragePartial     = "partial"
	CoverageUnavailable = "unavailable"
)

// Amount is a sum of estimated usage, at stored precision.
type Amount struct {
	Input      int64   `json:"input"`
	CacheWrite int64   `json:"cache_write"`
	CacheRead  int64   `json:"cache_read"`
	Output     int64   `json:"output"`
	Dollars    float64 `json:"dollars"`
}

// Add sums o into a.
func (a *Amount) Add(o Amount) {
	a.Input += o.Input
	a.CacheWrite += o.CacheWrite
	a.CacheRead += o.CacheRead
	a.Output += o.Output
	a.Dollars += o.Dollars
}

// OtherReason is one attribution reason inside Other.
type OtherReason struct {
	Reason string `json:"reason"`
	Amount `tstype:",extends"`
}

// UsageGroup is one Agent group's day. Reasons is set on Other only and adds up
// to the group's amount.
type UsageGroup struct {
	Group   string `json:"group"`
	Amount  `tstype:",extends"`
	Reasons []OtherReason `json:"reasons,omitempty"`
}

// Day is one local Stats day. Groups is empty on an observed zero day and on
// an unavailable one; Coverage tells them apart.
type Day struct {
	Day      string       `json:"day"`
	Coverage string       `json:"coverage"`
	Groups   []UsageGroup `json:"groups"`
}

// Usage has one Day per entry of Stats.Days. Coming days carry no point.
type Usage struct {
	Days []Day `json:"days"`
}
