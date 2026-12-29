package check

import (
	"fmt"
	"slices"
	"strings"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/brief/namesel"
)

// fewFailures is how many failures a kind lists without naming a dominant error.
const fewFailures = 3

// dominantCause returns the most common non-empty line and how often it occurs;
// the earliest wins a tie.
func dominantCause(causes []string) (string, int) {
	counts := map[string]int{}
	best, bestN := "", 0
	for _, c := range causes {
		if c == "" {
			continue
		}
		counts[c]++
		if counts[c] > bestN {
			best, bestN = c, counts[c]
		}
	}
	return best, bestN
}

// failedTests lists every failure of a test kind once, then each test that is
// only over its slow limit.
func (k KindResult) failedTests() []string {
	var names []string
	for _, f := range k.Failures {
		if !slices.Contains(names, f) {
			names = append(names, f)
		}
	}
	for _, slow := range slices.Compact(slices.Clone(k.SlowTests)) {
		if !slices.ContainsFunc(k.Failures, func(f string) bool { return namesel.Names(f, slow) }) {
			names = append(names, slow+" (over the slow limit)")
		}
	}
	return names
}

// failedHeading heads the n names of failedTests.
func (k KindResult) failedHeading(n int) string {
	passed := 0
	for _, f := range k.Flaky {
		if !slices.Contains(k.SlowTests, f) {
			passed++
		}
	}
	if passed > 0 {
		return fmt.Sprintf("failed tests (%d; %d more passed when re-run alone):", n, passed)
	}
	return fmt.Sprintf("failed tests (%d):", n)
}

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// Render is the text `gx check` prints and writes to the summary file: the
// summary path, one line per kind, the log and tail of each failing kind, then
// the overall result.
func (r Result) Render() string {
	var b strings.Builder
	fmt.Fprintln(&b, r.Summary)
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "warning: ignored config key: %s\n", w)
	}
	if r.Affected != "" {
		fmt.Fprintln(&b, r.Affected)
	}
	for _, k := range r.Kinds {
		detail := k.Reason
		if k.Status != StatusSkip {
			detail = fmt.Sprintf("%.2fs", k.Duration.Seconds())
		}
		fmt.Fprintf(&b, "%-4s  %-9s  %s\n", k.Status, k.Kind, detail)
		for _, n := range k.Notes {
			fmt.Fprintf(&b, "      %s\n", n)
		}
		for _, w := range k.Warnings {
			fmt.Fprintf(&b, "      warning: %s\n", w)
		}
	}
	failed, failedTests := 0, 0
	for _, k := range r.Kinds {
		if k.Status != StatusFail {
			continue
		}
		failed++
		fmt.Fprintf(&b, "\n%s log: %s\n", k.Kind, k.Log)
		if line, n := dominantCause(k.Causes); len(k.Failures) > fewFailures && n > 1 {
			fmt.Fprintf(&b, "  most common error (%d of %d failures): %s\n", n, len(k.Failures), line)
		}
		names := k.Failures
		if k.Kind == kindTest {
			if names = k.failedTests(); len(names) > 0 {
				failedTests += len(names)
				fmt.Fprintln(&b, k.failedHeading(len(names)))
			}
		}
		for _, name := range names {
			fmt.Fprintf(&b, "  %s\n", name)
			if notes := k.Unfinished[name]; notes != "" {
				fmt.Fprintf(&b, "    %s\n", strings.ReplaceAll(notes, "\n", "\n    "))
			}
		}
		tail := brief.TrimTail(k.Tail)
		if k.Kind == "typecheck" {
			tail = brief.DiagnosticLines(tail)
			tail = tail[max(0, len(tail)-tailLines):]
		}
		for _, line := range slices.Concat(k.Report, tail) {
			fmt.Fprintf(&b, "  %s\n", line)
		}
		if k.Kind == "typecheck" {
			fmt.Fprintf(&b, "  rerun: gx check --kind typecheck\n")
		}
	}
	switch r.Exit {
	case ExitFail:
		counts := plural(failed, "kind") + " failed"
		if failedTests > 0 {
			counts += ", " + plural(failedTests, "test") + " failed"
		}
		fmt.Fprintf(&b, "\nFAIL (%s)\n", counts)
	case ExitNone:
		fmt.Fprintln(&b, "\nno applicable checks")
	default:
		fmt.Fprintln(&b, "\nPASS")
	}
	return b.String()
}
