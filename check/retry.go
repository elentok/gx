package check

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/elentok/gx/brief"
)

// maxRetriedFailures is the most failing tests a test kind re-runs. More than
// that is a broken branch, not flakes, and re-running them all only adds time.
const maxRetriedFailures = 10

// retryFailures re-runs each failing test of the kind once, alone. A test that
// then passes is a flake: it leaves the kind's failures and the kind's warnings
// name it. The kind passes when every failure passed on the re-run.
//
// A failure it cannot narrow to one test (a build error, a package that did not
// start, a name no tool can split) stays, and so does the kind's failure.
func (r *runner) retryFailures(res *KindResult) {
	if res.Kind != kindTest || res.Status != StatusFail || len(res.Failures) == 0 || res.Report != nil {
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
	total := 0
	for _, l := range lines {
		total += len(l.Failed)
	}
	if total == 0 {
		return
	}
	if total > maxRetriedFailures {
		res.Warnings = append(res.Warnings, fmt.Sprintf("%d tests failed, over the %d the check re-runs; none was re-run", total, maxRetriedFailures))
		return
	}
	var flaky []string
	cleared := map[string]bool{}
	for _, l := range lines {
		for _, name := range l.Failed {
			if r.rerunPasses(l, name) {
				cleared[name] = true
				flaky = append(flaky, name)
			}
		}
	}
	if len(flaky) == 0 {
		return
	}
	slices.Sort(flaky)
	res.Flaky = flaky
	for _, name := range flaky {
		res.Warnings = append(res.Warnings, fmt.Sprintf("flaky test %s failed, then passed when re-run alone", name))
	}
	slices.Sort(res.Warnings)
	var left []string
	for _, f := range res.Failures {
		if !isCleared(f, cleared) {
			left = append(left, f)
		}
	}
	if len(left) > 0 {
		res.Failures = left
		return
	}
	res.Status, res.Failures, res.Unfinished, res.Causes, res.Tail = StatusPass, nil, nil, nil, nil
}

// isCleared reports whether the failure f names a test in cleared. A failure
// is `location.name`, then ` file:line` when the log has it; the index names a
// vitest or playwright test without its directory, so a suffix match covers
// them too.
func isCleared(f string, cleared map[string]bool) bool {
	if cleared[f] {
		return true
	}
	for name := range cleared {
		if strings.HasPrefix(f, name+" ") || strings.HasSuffix(f, name) {
			return true
		}
	}
	return false
}

// rerunPasses runs one failing test of a `gx brief` call again, alone, and
// reports whether it passed. A tool that cannot narrow, or a name it cannot
// split, reports false.
func (r *runner) rerunPasses(l brief.IndexEntry, name string) bool {
	tool, ok := brief.ToolByName(l.Tool)
	if !ok {
		return false
	}
	_, test := tool.SplitTestName(name)
	if test == "" {
		return false
	}
	args := tool.NarrowArgs(l.Args, test)
	if args == nil {
		return false
	}
	kind := l.CheckKind + rerunKindSuffix
	exit, _ := brief.RunOutcome(tool, brief.Options{Dir: l.Dir, Args: args, DataDir: r.dataDir, StateDir: r.stateDir, Out: io.Discard, Env: r.childEnv(kind), CheckRun: r.runID, CheckKind: kind, Attempt: max(l.Attempt, 1) + 1})
	return exit == brief.ExitPass
}
