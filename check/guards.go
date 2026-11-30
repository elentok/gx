package check

import (
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/brief"
)

// guardMessageRE matches the first line of a go test message (continuation
// lines are indented further), or of a panic.
var guardMessageRE = regexp.MustCompile(`^ {4}[\w.-]+\.go:\d+:(\s|$)|^panic: `)

// reportGuard adds what one guards command found to res.Report: the failures of
// the brief runs it started, else, when it failed, the end of its own output,
// which starts at byte from of the log. It must follow every guards command, so
// a failed run a passing command swallowed is not charged to the next one.
func (r *runner) reportGuard(res *KindResult, from int64, failed bool) {
	var runs []brief.IndexEntry
	if lines, err := brief.ReadIndex(r.dataDir); err == nil {
		runs = slices.DeleteFunc(lines, func(l brief.IndexEntry) bool {
			return l.CheckRun != r.runID || l.CheckKind != res.Kind || l.Exit == 0
		})
	}
	fresh := runs[min(r.guardRuns, len(runs)):]
	r.guardRuns = len(runs)
	if !failed {
		return
	}
	var report []string
	for _, run := range fresh {
		report = append(report, violations(run)...)
	}
	if len(report) == 0 {
		if data, err := os.ReadFile(res.Log); err == nil && from < int64(len(data)) {
			report = brief.TrimTail(tailOf(data[from:], tailLines))
		}
	}
	res.Report = append(res.Report, report...)
}

// violations re-parses the log of a failed brief run: each failure's full name,
// then the first line of each of its messages, uncut. Nil when the log cannot be
// read or parsed.
func violations(run brief.IndexEntry) []string {
	tool, ok := brief.ToolByName(run.Tool)
	if !ok {
		return nil
	}
	data, err := os.ReadFile(run.Log)
	if err != nil {
		return nil
	}
	var out []string
	for _, u := range tool.Parse(data, run.Exit).Failures {
		out = append(out, u.String())
		lines := strings.Split(u.Text, "\n")
		messages := slices.DeleteFunc(slices.Clone(lines), func(l string) bool { return !guardMessageRE.MatchString(l) })
		switch {
		case len(messages) > 0:
		case u.Kind == brief.KindTest:
			messages = []string{brief.FirstErrorLine(u.Text)}
		default:
			// A build or package failure has no test messages; every line counts.
			messages = lines
		}
		for _, m := range messages {
			if m = strings.TrimSpace(m); m != "" {
				out = append(out, "  "+m)
			}
		}
	}
	return out
}
