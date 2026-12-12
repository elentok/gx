package spendcollect

import (
	"os"
	"regexp"
	"time"

	"github.com/elentok/gx/spendstore"
)

// rolloutDay is the date in a rollout's file name, as Codex writes it.
var rolloutDay = regexp.MustCompile(`rollout-(\d{4}-\d{2}-\d{2})T`)

// codexDays collects what one Codex fill learned about days: the earliest
// rollout start and the days an unreadable rollout touches.
type codexDays struct {
	loc     *time.Location
	first   string
	partial map[string]bool
}

func (c *codexDays) seen(start time.Time) {
	if !start.IsZero() {
		c.note(start.In(c.loc).Format(time.DateOnly))
	}
}

func (c *codexDays) note(day string) {
	if c.first == "" || day < c.first {
		c.first = day
	}
}

// touch marks every day from the rollout's start (its file name, else its last
// write) to its last write partial: its spend cannot be counted.
func (c *codexDays) touch(path string) {
	info, err := os.Stat(path)
	if err != nil {
		return
	}
	end := info.ModTime().In(c.loc).Format(time.DateOnly)
	start := end
	if m := rolloutDay.FindStringSubmatch(path); m != nil && m[1] < end {
		start = m[1]
	}
	for _, d := range daysBetween(start, end) {
		c.partial[d] = true
		c.note(d)
	}
}

// store writes the state of every day from the first rollout to today. A day
// already stored with the same state is not written again.
func (c *codexDays) store(st *spendstore.Store) error {
	first, err := st.CoverageFirstDay(spendstore.HarnessCodex)
	if err != nil {
		return err
	}
	if first == "" || (c.first != "" && c.first < first) {
		first = c.first
	}
	if first == "" {
		return nil
	}
	today := time.Now().In(c.loc).Format(time.DateOnly)
	have, err := st.Coverages(spendstore.HarnessCodex, first, today)
	if err != nil {
		return err
	}
	for _, d := range daysBetween(first, today) {
		want := spendstore.CoverageObserved
		if c.partial[d] {
			want = spendstore.CoveragePartial
		}
		if have[d] == want {
			continue
		}
		if err := st.SetCoverage(spendstore.HarnessCodex, d, want); err != nil {
			return err
		}
	}
	return nil
}

// DayCoverage is the coverage of one local day for each harness.
type DayCoverage struct {
	Day    string
	Claude string
	Codex  string
}

// Coverage returns one state per local day from..to (inclusive) and harness.
//
// Claude: the stored state, else observed when the day holds records, else
// unavailable; a day with a record that has no time is partial. Codex: the
// stored state; a day before the first rollout has none and is unavailable.
func Coverage(st *spendstore.Store, from, to string) ([]DayCoverage, error) {
	stored, err := st.Coverages(spendstore.HarnessClaude, from, to)
	if err != nil {
		return nil, err
	}
	codex, err := st.Coverages(spendstore.HarnessCodex, from, to)
	if err != nil {
		return nil, err
	}
	sums, err := st.SumDays(spendstore.HarnessClaude, from, to)
	if err != nil {
		return nil, err
	}
	untimed, err := st.UntimedDays()
	if err != nil {
		return nil, err
	}
	claude := spendstore.ClaudeCoverage(stored, sums)
	noTime := map[string]bool{}
	for _, d := range untimed {
		noTime[d] = true
	}
	var out []DayCoverage
	for _, d := range daysBetween(from, to) {
		c := DayCoverage{Day: d, Claude: claude[d], Codex: codex[d]}
		switch {
		case noTime[d]:
			c.Claude = spendstore.CoveragePartial
		case c.Claude == "":
			c.Claude = spendstore.CoverageUnavailable
		}
		if c.Codex == "" {
			c.Codex = spendstore.CoverageUnavailable
		}
		out = append(out, c)
	}
	return out, nil
}

// daysBetween lists the days from..to inclusive.
func daysBetween(from, to string) []string {
	start, err1 := time.Parse(time.DateOnly, from)
	end, err2 := time.Parse(time.DateOnly, to)
	if err1 != nil || err2 != nil {
		return nil
	}
	var out []string
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		out = append(out, d.Format(time.DateOnly))
	}
	return out
}
