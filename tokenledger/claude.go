package tokenledger

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"time"

	"github.com/elentok/gx/fsutil"
)

// ClaudeFileName is the corrected Claude usage store. It is separate from the
// legacy token ledger, which keeps its own contract.
const ClaudeFileName = "claude-usage.json"

// Day coverage states.
const (
	// CoverageObserved: persisted evidence covers the whole local day.
	CoverageObserved = "observed"
	// CoveragePartial: usage or evidence exists but the day is not fully covered.
	CoveragePartial = "partial"
	// CoverageUnavailable: no recovered detail and no coverage evidence.
	CoverageUnavailable = "unavailable"
)

// Response is one reconciled Claude response. ID is the stable identity;
// committing the same ID again replaces the earlier contribution.
type Response struct {
	ID         string  `json:"id"`
	Day        string  `json:"day"`
	Project    string  `json:"project"`
	Group      string  `json:"group"`
	Reason     string  `json:"reason,omitempty"`
	Input      int64   `json:"input"`
	CacheWrite int64   `json:"cacheWrite"`
	CacheRead  int64   `json:"cacheRead"`
	Output     int64   `json:"output"`
	Dollars    float64 `json:"dollars"`
}

// Interval is a half-open time span [Start, End).
type Interval struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// ClaudeCommit is one durable operation: responses, the intervals the
// collector observed in a transcript store, the intervals it knows it missed,
// and progress checkpoints. Nothing is visible unless all of it is written.
type ClaudeCommit struct {
	// Store scopes Observed and Gaps to the configured transcript store.
	Store     string
	Responses []Response
	Observed  []Interval
	// Gaps are intervals lost to an interruption. A gap stays until a later
	// Observed interval covers it.
	Gaps []Interval
	// Progress sets opaque checkpoints (for example per source file).
	Progress map[string]string
}

// ClaudeBucket is one day's usage of a project, group and reason.
type ClaudeBucket struct {
	Project    string
	Group      string
	Reason     string
	Input      int64
	CacheWrite int64
	CacheRead  int64
	Output     int64
	Dollars    float64
}

// ClaudeDay is one local day read back with its coverage.
type ClaudeDay struct {
	Day      string
	Coverage string
	Buckets  []ClaudeBucket
}

type storeCoverage struct {
	Observed []Interval `json:"observed,omitempty"`
	Gaps     []Interval `json:"gaps,omitempty"`
}

type claudeData struct {
	Responses map[string]Response      `json:"responses"`
	Coverage  map[string]storeCoverage `json:"coverage"`
	Progress  map[string]string        `json:"progress"`
}

// ClaudeLedger is a handle on the corrected store. Every call reads the file
// fresh, so several handles and processes see each other's writes.
type ClaudeLedger struct {
	dir  string
	path string
}

// OpenClaude opens the corrected store in stateDir. A missing file is empty.
func OpenClaude(stateDir string) *ClaudeLedger {
	return &ClaudeLedger{dir: stateDir, path: filepath.Join(stateDir, ClaudeFileName)}
}

func (c *ClaudeLedger) load() (claudeData, error) {
	var d claudeData
	b, err := os.ReadFile(c.path)
	if err != nil && !os.IsNotExist(err) {
		return d, err
	}
	if err == nil {
		if err := json.Unmarshal(b, &d); err != nil {
			return d, err
		}
	}
	if d.Responses == nil {
		d.Responses = map[string]Response{}
	}
	if d.Coverage == nil {
		d.Coverage = map[string]storeCoverage{}
	}
	if d.Progress == nil {
		d.Progress = map[string]string{}
	}
	return d, nil
}

// Commit applies cm in one locked, atomic file write.
func (c *ClaudeLedger) Commit(cm ClaudeCommit) error {
	return withLock(c.dir, func() error {
		d, err := c.load()
		if err != nil {
			return err
		}
		for _, r := range cm.Responses {
			d.Responses[r.ID] = r
		}
		cov := d.Coverage[cm.Store]
		cov.Gaps = subtract(cov.Gaps, cm.Observed)
		cov.Observed = union(append(cov.Observed, cm.Observed...))
		cov.Gaps = union(append(cov.Gaps, cm.Gaps...))
		if cm.Store != "" || len(cm.Observed) > 0 || len(cm.Gaps) > 0 {
			d.Coverage[cm.Store] = cov
		}
		maps.Copy(d.Progress, cm.Progress)
		b, err := json.MarshalIndent(d, "", "  ")
		if err != nil {
			return err
		}
		return fsutil.WriteFileAtomic(c.path, b)
	})
}

// Progress returns the checkpoint stored under key.
func (c *ClaudeLedger) Progress(key string) (string, bool, error) {
	d, err := c.load()
	v, ok := d.Progress[key]
	return v, ok, err
}

// Responses returns every stored response by ID.
func (c *ClaudeLedger) Responses() (map[string]Response, error) {
	d, err := c.load()
	return d.Responses, err
}

// CoverageSpan returns the first and last local day touched by the observed
// intervals and gaps of store, or "" when it has none.
func (c *ClaudeLedger) CoverageSpan(store string, loc *time.Location) (first, last string, err error) {
	d, err := c.load()
	if err != nil {
		return "", "", err
	}
	cov := d.Coverage[store]
	for _, iv := range append(append([]Interval{}, cov.Observed...), cov.Gaps...) {
		s := iv.Start.In(loc).Format(DayLayout)
		// End is exclusive: an interval ending at midnight does not touch that day.
		e := iv.End.Add(-time.Nanosecond).In(loc).Format(DayLayout)
		if first == "" || s < first {
			first = s
		}
		if e > last {
			last = e
		}
	}
	return first, last, nil
}

// Range reads every local day from..to (inclusive, "2006-01-02") together
// with its coverage in store, so one read gives a consistent answer.
func (c *ClaudeLedger) Range(store, from, to string, loc *time.Location) ([]ClaudeDay, error) {
	d, err := c.load()
	if err != nil {
		return nil, err
	}
	start, err := time.ParseInLocation(DayLayout, from, loc)
	if err != nil {
		return nil, err
	}
	end, err := time.ParseInLocation(DayLayout, to, loc)
	if err != nil {
		return nil, err
	}
	type bk struct{ day, project, group, reason string }
	sums := map[bk]*ClaudeBucket{}
	for _, r := range d.Responses {
		k := bk{r.Day, r.Project, r.Group, r.Reason}
		b := sums[k]
		if b == nil {
			b = &ClaudeBucket{Project: r.Project, Group: r.Group, Reason: r.Reason}
			sums[k] = b
		}
		b.Input += r.Input
		b.CacheWrite += r.CacheWrite
		b.CacheRead += r.CacheRead
		b.Output += r.Output
		b.Dollars += r.Dollars
	}
	cov := d.Coverage[store]
	var out []ClaudeDay
	for t := start; !t.After(end); t = t.AddDate(0, 0, 1) {
		day := t.Format(DayLayout)
		cd := ClaudeDay{Day: day}
		for k, b := range sums {
			if k.day == day {
				cd.Buckets = append(cd.Buckets, *b)
			}
		}
		sort.Slice(cd.Buckets, func(i, j int) bool {
			a, b := cd.Buckets[i], cd.Buckets[j]
			return a.Project+"\x00"+a.Group+"\x00"+a.Reason < b.Project+"\x00"+b.Group+"\x00"+b.Reason
		})
		cd.Coverage = dayCoverage(cov, t, t.AddDate(0, 0, 1), len(cd.Buckets) > 0)
		out = append(out, cd)
	}
	return out, nil
}

func dayCoverage(cov storeCoverage, from, to time.Time, hasUsage bool) string {
	day := Interval{from, to}
	covered := subtract(clip(cov.Observed, day), cov.Gaps)
	switch {
	case len(covered) == 1 && covered[0].Start.Equal(day.Start) && covered[0].End.Equal(day.End):
		return CoverageObserved
	case hasUsage || len(covered) > 0 || len(clip(cov.Gaps, day)) > 0:
		return CoveragePartial
	}
	return CoverageUnavailable
}

func clip(in []Interval, to Interval) []Interval {
	var out []Interval
	for _, i := range in {
		s, e := i.Start, i.End
		if s.Before(to.Start) {
			s = to.Start
		}
		if e.After(to.End) {
			e = to.End
		}
		if s.Before(e) {
			out = append(out, Interval{s, e})
		}
	}
	return out
}

// union returns in sorted with overlapping and touching spans merged.
func union(in []Interval) []Interval {
	in = slices.DeleteFunc(slices.Clone(in), func(i Interval) bool { return !i.Start.Before(i.End) })
	slices.SortFunc(in, func(a, b Interval) int { return a.Start.Compare(b.Start) })
	var out []Interval
	for _, i := range in {
		if n := len(out); n > 0 && !i.Start.After(out[n-1].End) {
			if i.End.After(out[n-1].End) {
				out[n-1].End = i.End
			}
			continue
		}
		out = append(out, i)
	}
	return out
}

// subtract removes every span of cut from in.
func subtract(in, cut []Interval) []Interval {
	out := union(in)
	for _, c := range union(cut) {
		var next []Interval
		for _, i := range out {
			if !c.Start.Before(i.End) || !c.End.After(i.Start) {
				next = append(next, i)
				continue
			}
			if i.Start.Before(c.Start) {
				next = append(next, Interval{i.Start, c.Start})
			}
			if i.End.After(c.End) {
				next = append(next, Interval{c.End, i.End})
			}
		}
		out = next
	}
	return out
}
