package stats

import (
	"path/filepath"
	"slices"
	"time"

	"github.com/elentok/gx/brief/failname"
	"github.com/elentok/gx/check"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/wire/statschecks"
	"github.com/elentok/gx/tickets"
)

// buildChecks is the Checks section, read from the check records of the shown
// projects and nothing else (ADR 0041).
func buildChecks(dirs config.Dirs, ticketStore, project string, win limits.StatsWindow) (statschecks.StatsChecks, error) {
	var out statschecks.StatsChecks
	dataDir, err := dirs.DataDir()
	if err != nil {
		return out, err
	}
	projects, err := checkProjects(ticketStore, project)
	if err != nil {
		return out, err
	}
	changed, auto, full := newCheckTally(len(win.Days)), newCheckTally(len(win.Days)), newCheckTally(len(win.Days))
	var oldest, oldestTimed time.Time
	for _, p := range projects {
		recs, err := check.ReadHistory(dataDir, p)
		if err != nil {
			return out, err
		}
		runs := timedRuns(recs)
		// Taken from every run, since a total may be older than the shown range.
		totals := totalRuns(runs)
		for _, r := range runs {
			at := r.at
			day := win.Bucket(at)
			if day < 0 {
				continue
			}
			switch {
			case r.Auto:
				auto.add(day, r.Record)
				auto.addTests(day, r.TestsRun, totalFor(totals, at))
			case r.Scope == "full":
				full.add(day, r.Record)
			default:
				changed.add(day, r.Record)
			}
			if oldest.IsZero() || at.Before(oldest) {
				oldest = at
			}
			if r.RunMS > 0 && (oldestTimed.IsZero() || at.Before(oldestTimed)) {
				oldestTimed = at
			}
		}
	}
	out.Changed, out.Auto, out.Full = changed.group(), auto.group(), full.group()
	out.OldestRun, out.OldestTimedRun = localStamp(oldest), localStamp(oldestTimed)
	return out, nil
}

// checkProjects names the record files to read: the picked project's, else
// those of the ticket store's projects. Only a plain file name is read, so
// that a request cannot reach other files.
func checkProjects(ticketStore, project string) ([]string, error) {
	names := []string{project}
	if project == "" {
		dirs, err := tickets.ProjectDirs(ticketStore)
		if err != nil {
			return nil, err
		}
		names = names[:0]
		for _, d := range dirs {
			names = append(names, tickets.ProjectName(d))
		}
		slices.Sort(names)
		names = slices.Compact(names)
	}
	return slices.DeleteFunc(names, func(n string) bool { return n != filepath.Base(n) || n == ".." }), nil
}

func localStamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(time.Local).Format(time.RFC3339)
}

// timedRun is a record of a run that had checks to run, with its parsed time.
type timedRun struct {
	check.Record
	at time.Time
}

func timedRuns(recs []check.Record) []timedRun {
	var out []timedRun
	for _, r := range recs {
		if r.Exit != check.ExitPass && r.Exit != check.ExitFail {
			continue
		}
		at, err := time.Parse(time.RFC3339, r.Time)
		if err != nil {
			continue
		}
		out = append(out, timedRun{r, at})
	}
	return out
}

// totalRuns are the runs whose test count can stand for all tests of their
// project.
func totalRuns(runs []timedRun) []timedRun {
	return slices.DeleteFunc(slices.Clone(runs), func(r timedRun) bool {
		everything := r.Scope == "full" || (r.Affected != nil && r.Affected.Fallback != nil)
		return !everything || r.TestsRun == 0
	})
}

// totalFor is the number of all tests for a run at the given time, or 0 when
// there is none.
func totalFor(totals []timedRun, at time.Time) int {
	from := at.AddDate(0, 0, -30)
	total := 0
	for _, r := range totals {
		if !r.at.Before(from) && !r.at.After(at) {
			total = max(total, r.TestsRun)
		}
	}
	return total
}

// checkBucket sums the runs of one day or of the range. The run times and test
// numbers are kept, because a median cannot be summed.
type checkBucket struct {
	point             statschecks.StatsCheckPoint
	ms, tests, shares []int64
}

// checkTally holds the buckets of one group.
type checkTally struct {
	days  []checkBucket
	total checkBucket
}

func newCheckTally(days int) *checkTally {
	return &checkTally{days: make([]checkBucket, days)}
}

// buckets are those that a run of the given day counts in.
func (t *checkTally) buckets(day int) [2]*checkBucket {
	return [2]*checkBucket{&t.days[day], &t.total}
}

// shareScale is the share of all tests in the unit shares are kept in, fine
// enough that rounding to whole percent happens after the median.
const shareScale = 1_000_000

// addTests counts the tests of one run; a count or total of 0 is an absent one.
func (t *checkTally) addTests(day, count, total int) {
	if count == 0 {
		return
	}
	for _, b := range t.buckets(day) {
		b.tests = append(b.tests, int64(count))
		if total != 0 {
			b.shares = append(b.shares, int64(min(count, total))*shareScale/int64(total))
		}
	}
}

func (t *checkTally) add(day int, r check.Record) {
	failedTests := countFailedTests(r)
	for _, b := range t.buckets(day) {
		if r.Exit == check.ExitFail {
			b.point.Failed++
		} else {
			b.point.Passed++
		}
		b.point.FailedTests += failedTests
		if r.RunMS > 0 {
			b.ms = append(b.ms, r.RunMS)
		}
	}
}

// finish is the bucket's point with its medians.
func (b checkBucket) finish() statschecks.StatsCheckPoint {
	p := b.point
	p.RunMS = optMedianMs(b.ms)
	p.TestsRun = optMedianMs(b.tests)
	p.SharePct = optPercent(b.shares)
	return p
}

func (t *checkTally) group() statschecks.StatsCheckGroup {
	days := make([]statschecks.StatsCheckPoint, len(t.days))
	for i, b := range t.days {
		days[i] = b.finish()
	}
	return statschecks.StatsCheckGroup{Days: days, Range: t.total.finish()}
}

// optPercent is the median of shares in whole percent.
func optPercent(shares []int64) *int {
	if len(shares) == 0 {
		return nil
	}
	pct := int((medianMs(shares)*100 + shareScale/2) / shareScale)
	return &pct
}

func optMedianMs(xs []int64) *int64 {
	if len(xs) == 0 {
		return nil
	}
	m := medianMs(xs)
	return &m
}

// countFailedTests is the number of tests that failed in one run. A slow test
// that passed is in both Failed and Slow, so each slow name takes one entry
// away.
func countFailedTests(r check.Record) int {
	names := map[string]bool{}
	for _, k := range r.Kinds {
		if k.Kind != "test" {
			continue
		}
		left := map[string]int{}
		for _, n := range k.Failed {
			left[n]++
		}
		for _, n := range k.Slow {
			left[n]--
		}
		for n, count := range left {
			if count > 0 && failname.IsTest(n) {
				names[n] = true
			}
		}
	}
	return len(names)
}
