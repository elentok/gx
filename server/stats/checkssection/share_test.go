package checkssection_test

import (
	"testing"

	"github.com/elentok/gx/check"
)

// auto is an Auto run n days ago that ran count tests.
func auto(n, count int) check.Record {
	return run(n, 12, 0, check.Record{Auto: true, TestsRun: count})
}

// full is a Full run n days ago, the source of a total.
func full(n, count int) check.Record {
	return run(n, 12, 0, check.Record{Scope: "full", TestsRun: count})
}

// counted renders a passed point with the given number of runs and test numbers.
func counted(passed, numbers string) string {
	return `{"passed":` + passed + `,"failed":0,"failed_tests":0` + numbers + `}`
}

func TestChecks_ShareOfAllTestsUsesTheTotalOfThe30DaysBeforeARun(t *testing.T) {
	t.Parallel()
	fallback := run(3, 12, 0, check.Record{TestsRun: 200, Affected: &check.AffectedRecord{Fallback: &check.FallbackRecord{Reason: "r"}}})
	autoFull := run(3, 12, 0, check.Record{Auto: true, Scope: "full", TestsRun: 200})
	for _, c := range []struct {
		name string
		recs []check.Record
		want string
	}{
		{"full run", []check.Record{full(3, 200), auto(1, 50)}, counted("1", `,"tests_run":50,"share_pct":25`)},
		{"fallback", []check.Record{fallback, auto(1, 50)}, counted("1", `,"tests_run":50,"share_pct":25`)},
		{"auto full run", []check.Record{autoFull, auto(1, 50)}, counted("1", `,"tests_run":50,"share_pct":25`)},
		{"largest total", []check.Record{full(4, 100), full(3, 200), full(2, 80), auto(1, 50)}, counted("1", `,"tests_run":50,"share_pct":25`)},
		{"30 days before", []check.Record{full(31, 200), auto(1, 50)}, counted("1", `,"tests_run":50,"share_pct":25`)},
		{"older than 30 days", []check.Record{full(32, 200), auto(1, 50)}, counted("1", `,"tests_run":50`)},
		{"later run", []check.Record{auto(1, 50), run(1, 13, 0, check.Record{Scope: "full", TestsRun: 200})}, counted("1", `,"tests_run":50`)},
		{"above the total", []check.Record{full(3, 40), auto(1, 50)}, counted("1", `,"tests_run":50,"share_pct":100`)},
		{"no total", []check.Record{run(3, 12, 0, check.Record{TestsRun: 200}), auto(1, 50)}, counted("1", `,"tests_run":50`)},
		{"run without a count", []check.Record{full(3, 200), auto(1, 50), auto(1, 0)}, counted("2", `,"tests_run":50,"share_pct":25`)},
		{"no counted run", []check.Record{full(3, 200), auto(1, 0)}, counted("1", "")},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := serve(t, map[string][]check.Record{"one": c.recs})("?project=one")
			wantPoint(t, "day", onDay(t, s, s.Checks.Auto, 1), c.want)
		})
	}
}

func TestChecks_AutoFullRunsAloneHaveAShare(t *testing.T) {
	t.Parallel()
	autoFull := func(n, count int) check.Record {
		return run(n, 12, 0, check.Record{Auto: true, Scope: "full", TestsRun: count})
	}
	s := serve(t, map[string][]check.Record{"one": {autoFull(2, 200), autoFull(1, 100)}})("?project=one")
	wantPoint(t, "day", onDay(t, s, s.Checks.Auto, 1), counted("1", `,"tests_run":100,"share_pct":50`))
}

// The total of the run of 20 days ago is older than the shown range.
func TestChecks_RangeTestNumbersAreMediansOverTheRuns(t *testing.T) {
	t.Parallel()
	get := serve(t, map[string][]check.Record{"one": {
		full(40, 1000),
		auto(20, 100),
		auto(20, 200),
		auto(20, 900),
		auto(2, 400),
	}})
	s := get("?project=one&range=30")
	wantPoint(t, "day 20", onDay(t, s, s.Checks.Auto, 20), counted("3", `,"tests_run":200,"share_pct":20`))
	wantPoint(t, "day 2", onDay(t, s, s.Checks.Auto, 2), counted("1", `,"tests_run":400`))
	wantPoint(t, "range", point(s.Checks.Auto.Range), counted("4", `,"tests_run":300,"share_pct":20`))
	wantPoint(t, "full range", point(s.Checks.Full.Range), counted("0", ""))
}

func TestChecks_AllProjectsShareUsesEachRunsOwnTotal(t *testing.T) {
	t.Parallel()
	get := serve(t, map[string][]check.Record{
		"one": {full(3, 100), auto(1, 50)},
		"two": {full(3, 1000), auto(1, 100)},
	})
	s := get("")
	wantPoint(t, "day", onDay(t, s, s.Checks.Auto, 1), counted("2", `,"tests_run":75,"share_pct":30`))
}
