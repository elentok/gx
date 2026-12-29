package check

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"time"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/brief/namesel"
)

// maxRetriedFailures is the most failing tests a test kind re-runs. More than
// that is a broken branch, not flakes, and re-running them all only adds time.
const maxRetriedFailures = 10

// failedTest is one failed name of a `gx brief` index line.
type failedTest struct {
	line brief.IndexEntry
	name string
}

// rerunKey names a test that a check run re-runs at most once.
type rerunKey struct{ tool, dir, name string }

func (f failedTest) key() rerunKey { return rerunKey{f.line.Tool, f.line.Dir, f.name} }

// rerunResult is what the re-run of one test found. timed is false when the
// re-run reported no time for it.
type rerunResult struct {
	passed, timed bool
	took          time.Duration
}

func (res rerunResult) underLimit(limit time.Duration) bool {
	return res.passed && res.timed && res.took <= limit
}

// retryFailures re-runs each failing test of the kind once, alone. A test that
// then passes is a flake: it leaves the kind's failures and the kind's warnings
// name it. The kind passes when every failed name passed on its re-run.
//
// Under high load, a test that failed over its slow limit must also pass within
// it. Such tests are re-run whatever their number, so that a loaded machine's
// timeouts do not count against maxRetriedFailures.
//
// A failure it cannot narrow to one test (a build error, a package that did not
// start, a name no tool can split) stays, and so does the kind's failure.
func (r *runner) retryFailures(res *KindResult, slow SlowLimits, high func() bool) {
	// The index, not res.Failures, says what failed: a report that groups tests
	// with one cause names none of them for the log to list.
	if res.Kind != kindTest || res.Status != StatusFail || res.Report != nil {
		return
	}
	var lines []brief.IndexEntry
	err := brief.ScanIndex(r.dataDir, r.runID, func(l brief.IndexEntry) {
		if l.CheckRun == r.runID && l.CheckKind == res.Kind && len(l.Failed) > 0 {
			lines = append(lines, l)
		}
	})
	if err != nil {
		return
	}

	cleared := map[string]bool{}
	notes := map[string]string{}
	var broken []string
	judge := func(f failedTest) {
		limit := slow[f.line.Tool]
		first := time.Duration(f.line.TestDurations[f.name]) * time.Millisecond
		over := limit > 0 && first > limit
		again := r.rerun(f.line, f.name)
		passed := again.passed
		if over && high() {
			passed = again.underLimit(limit)
		}
		if !passed {
			broken = append(broken, f.name)
			return
		}
		cleared[f.name] = true
		if over {
			notes[f.name] = slowNote(first, limit, again)
		}
	}
	var pending []failedTest
	seen := map[rerunKey]bool{}
	total := 0
	for _, l := range lines {
		for _, name := range l.Failed {
			f := failedTest{l, name}
			if seen[f.key()] {
				continue
			}
			seen[f.key()] = true
			total++
			limit := slow[l.Tool]
			if limit > 0 && time.Duration(l.TestDurations[name])*time.Millisecond > limit && high() {
				judge(f)
			} else {
				pending = append(pending, f)
			}
		}
	}
	if total == 0 {
		return
	}
	var unrun []string
	if left := len(broken) + len(pending); left > maxRetriedFailures {
		for _, f := range pending {
			unrun = append(unrun, f.name)
		}
		switch {
		case len(unrun) == total:
			res.Warnings = append(res.Warnings, fmt.Sprintf("%d tests failed, over the %d the check re-runs; none was re-run", total, maxRetriedFailures))
		case len(unrun) > 0:
			res.Warnings = append(res.Warnings, fmt.Sprintf("%d tests are left failing, over the %d the check re-runs; %d of them were not re-run", left, maxRetriedFailures, len(unrun)))
		}
	} else {
		for _, f := range pending {
			judge(f)
		}
	}
	// A name can fail in two calls; one failing re-run keeps it failed.
	stays := append(broken, unrun...)
	for _, name := range stays {
		delete(cleared, name)
	}
	if len(cleared) == 0 {
		return
	}
	res.Flaky = slices.Sorted(maps.Keys(cleared))
	var flaky []string
	for _, name := range res.Flaky {
		flaky = append(flaky, fmt.Sprintf("flaky test %s failed, then passed when re-run alone", name)+notes[name])
	}
	// `gx brief failures` reads these to drop the cleared tests.
	appendToLog(res.Log, flaky)
	res.Warnings = append(res.Warnings, flaky...)
	slices.Sort(res.Warnings)
	var left []string
	for _, f := range res.Failures {
		if !isCleared(f, cleared) {
			left = append(left, f)
		}
	}
	// The log can list fewer failures than the index names.
	if len(left) == 0 {
		slices.Sort(stays)
		left = slices.Compact(stays)
	}
	if len(left) > 0 {
		res.Failures = left
		return
	}
	res.Status, res.Failures, res.Unfinished, res.Causes, res.Tail = StatusPass, nil, nil, nil, nil
}

// slowNote is what a flaky warning adds when the failed run was over limit.
func slowNote(first, limit time.Duration, again rerunResult) string {
	rerun := ""
	if again.timed {
		rerun = fmt.Sprintf("; re-run alone took %.2fs", again.took.Seconds())
	}
	return fmt.Sprintf(" (took %.2fs in the full run, over the %s slow limit%s; passed alone, but failed under load; check that your change did not slow it)", first.Seconds(), limit, rerun)
}

// isCleared reports whether the failure f names a test in cleared.
func isCleared(f string, cleared map[string]bool) bool {
	for name := range cleared {
		if namesel.Names(f, name) {
			return true
		}
	}
	return false
}

// rerun runs one test of a `gx brief` call again, alone, or returns what an
// earlier re-run of it in this check run found. A tool that cannot narrow, or a
// name it cannot split, does not pass.
func (r *runner) rerun(l brief.IndexEntry, name string) rerunResult {
	key := failedTest{l, name}.key()
	if res, ok := r.reruns[key]; ok {
		return res
	}
	tool, ok := brief.ToolByName(l.Tool)
	if !ok {
		return rerunResult{}
	}
	_, test := tool.SplitTestName(name)
	if test == "" {
		return rerunResult{}
	}
	args := tool.NarrowArgs(l.Args, test)
	if args == nil {
		return rerunResult{}
	}
	kind := l.CheckKind + rerunKindSuffix
	exit, outcome := brief.RunOutcome(tool, brief.Options{Dir: l.Dir, Args: args, DataDir: r.dataDir, StateDir: r.stateDir, Out: io.Discard, Env: r.childEnv(kind), CheckRun: r.runID, CheckKind: kind, Attempt: max(l.Attempt, 1) + 1})
	ms, timed := outcome.TestDurations[name]
	res := rerunResult{passed: exit == brief.ExitPass, timed: timed, took: time.Duration(ms) * time.Millisecond}
	if r.reruns == nil {
		r.reruns = map[rerunKey]rerunResult{}
	}
	r.reruns[key] = res
	return res
}
