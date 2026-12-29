// Package checkcount holds the rule by which a `gx check` test log's failures
// are counted: what its slow and flaky lines add to and take from the failures
// of its runs.
package checkcount

import (
	"bytes"
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/brief/namesel"
)

var (
	// SlowLineRE matches the line of a test over its slow limit.
	SlowLineRE  = regexp.MustCompile(`^\s*slow test (.+? took .+)$`)
	flakyLineRE = regexp.MustCompile(`^flaky test (.+?) failed, then passed when re-run alone`)
)

// Log is a check log taken apart.
type Log struct {
	Runs  [][]byte // the text of each run, ending with the line that endsRun took
	Ends  []string // that line; empty for the text after the last one
	slow  []string
	flaky []string
}

// Split cuts data into its runs and sets aside its slow and flaky lines.
func Split(data []byte, endsRun func(string) bool) Log {
	var l Log
	var run []byte
	for line := range bytes.Lines(data) {
		text := strings.TrimRight(string(line), "\r\n")
		if m := flakyLineRE.FindStringSubmatch(text); m != nil {
			l.flaky = append(l.flaky, m[1])
		} else if m := SlowLineRE.FindStringSubmatch(text); m != nil {
			l.slow = append(l.slow, m[1])
		} else if run = append(run, line...); endsRun(text) {
			l.Runs, l.Ends, run = append(l.Runs, run), append(l.Ends, text), nil
		}
	}
	l.Runs, l.Ends = append(l.Runs, run), append(l.Ends, "")
	return l
}

// Cleared reports whether a flaky line says that failure passed on its re-run.
func (l Log) Cleared(failure string) bool {
	return slices.ContainsFunc(l.flaky, func(name string) bool { return namesel.Names(failure, name) })
}

// Slow calls add once for each test over its slow limit, with the index of its
// failure, or -1 when it did not fail. rest is the line after "slow test ".
func (l Log) Slow(failures []string, add func(i int, rest string)) {
	seen := map[string]bool{}
	for _, rest := range l.slow {
		name, _, _ := strings.Cut(rest, " took ")
		if !seen[name] {
			seen[name] = true
			add(slices.IndexFunc(failures, func(f string) bool { return namesel.Names(f, name) }), rest)
		}
	}
}
