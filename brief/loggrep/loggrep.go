// Package loggrep searches the decoded output of a brief log.
package loggrep

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/elentok/gx/brief"
)

const (
	// maxMatches caps the matches Run prints; the rest are counted.
	maxMatches = 50
	// maxLineChars cuts longer matched lines.
	maxLineChars = 300
)

// logLine is one plain-text line of a log. test is empty outside any test.
type logLine struct{ test, text string }

// Matcher returns the byte range of the first match in a line; from is negative
// when there is none.
type Matcher func(line string) (from, to int)

// NewMatcher matches text literally, or with regex as an RE2 expression.
func NewMatcher(text string, regex bool) (Matcher, error) {
	if !regex {
		return func(s string) (int, int) {
			i := strings.Index(s, text)
			return i, i + len(text)
		}, nil
	}
	re, err := regexp.Compile(text)
	if err != nil {
		return nil, fmt.Errorf("invalid regular expression %q: %v", text, err)
	}
	return func(s string) (int, int) {
		loc := re.FindStringIndex(s)
		if loc == nil {
			return -1, -1
		}
		return loc[0], loc[1]
	}, nil
}

// Run prints the lines of a go test -json log, a vitest log or a `gx check`
// test.log that find matches, each with its test name. text is what was searched
// for. logPath empty means the log of the latest failed go-test run in the
// index. It exits 0 with matches, 1 with none and 2 when the log cannot be read.
func Run(dataDir, logPath, text string, find Matcher, w io.Writer) int {
	if logPath == "" {
		last, _, err := brief.LastIndexEntry(dataDir, func(e brief.IndexEntry) bool {
			return e.Exit != 0 && e.Tool == (brief.GoTest{}).Name()
		})
		if err != nil {
			return brief.CantRun(w, err.Error())
		}
		logPath = last.Log
		if logPath == "" {
			return brief.CantRun(w, "no failed go-test run in the index")
		}
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		return brief.CantRun(w, err.Error())
	}
	var lines []logLine
	if brief.IsCheckLog(data) {
		brief.ScanCheckLog(data, func(test, text string) { lines = append(lines, logLine{test, text}) })
	} else if vitest, ok := vitestLines(data); ok {
		lines = vitest
	} else {
		lines = goLogLines(data)
	}

	matches := 0
	for _, l := range lines {
		from, to := find(l.text)
		if from < 0 {
			continue
		}
		matches++
		if matches > maxMatches {
			continue
		}
		l.text = cutAround(l.text, from, to)
		if l.test != "" {
			l.text = l.test + ": " + l.text
		}
		fmt.Fprintln(w, l.text)
	}
	if matches > maxMatches {
		fmt.Fprintf(w, "[%d more matches cut]\n", matches-maxMatches)
	}
	if matches == 0 {
		fmt.Fprintf(w, "no matches for %q\n", text)
	}
	fmt.Fprintln(w, logPath)
	if matches == 0 {
		return brief.ExitFail
	}
	return brief.ExitPass
}

// cutAround cuts a line longer than maxLineChars to a window that shows the
// first match, the bytes from to of line, which a cut from the start could drop.
func cutAround(line string, from, to int) string {
	r := []rune(line)
	if len(r) <= maxLineChars {
		return line
	}
	at := utf8.RuneCountInString(line[:from])
	n := utf8.RuneCountInString(line[from:to])
	if at+n < maxLineChars {
		return string(r[:maxLineChars-1]) + "…"
	}
	keep := maxLineChars - 2 // room for both ellipses
	start := min(at-max(0, keep-n)/2, len(r)-keep)
	out := "…" + string(r[start:start+keep])
	if start+keep < len(r) {
		out += "…"
	}
	return out
}

// vitestLines reads a log that holds a vitest JSON report: the lines of each
// failure, named as `gx brief failures` takes them, and the output around the
// report. ok is false without a report that decodes.
func vitestLines(data []byte) (out []logLine, ok bool) {
	start := bytes.Index(data, []byte(`{"numTotalTestSuites"`))
	if start < 0 {
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(data[start:]))
	var report json.RawMessage
	if dec.Decode(&report) != nil {
		return nil, false
	}
	outcome := brief.Vitest{}.Parse(report, 0)
	if outcome.Summary == "" {
		return nil, false
	}
	add := func(test, text string) {
		for l := range strings.SplitSeq(text, "\n") {
			if l != "" {
				out = append(out, logLine{test, l})
			}
		}
	}
	add("", string(data[:start]))
	for _, u := range outcome.Failures {
		add(u.String(), brief.StripANSI(u.Text))
	}
	add("", string(data[start+int(dec.InputOffset()):]))
	return out, true
}

// goEvent holds the fields of a go test -json event that the search needs.
type goEvent struct {
	Action     string
	Package    string
	Test       string
	Output     string
	ImportPath string // build-output events
}

// goLogLines decodes the output events of a -json log into lines. go test
// splits a long line over several events, so the parts of one test are joined up
// to the newline. A line that is not JSON stays as it is.
func goLogLines(data []byte) []logLine {
	var out []logLine
	partial := map[string]string{}
	var open []string // names with a partial line, oldest first
	for _, raw := range bytes.Split(data, []byte("\n")) {
		var ev goEvent
		if len(raw) == 0 {
			continue
		}
		if raw[0] != '{' || json.Unmarshal(raw, &ev) != nil || ev.Action == "" {
			out = append(out, logLine{text: string(raw)})
			continue
		}
		if ev.Output == "" {
			continue
		}
		name := ev.Package
		if ev.Test != "" {
			name = brief.Unit{Location: ev.Package, Name: ev.Test}.String()
		} else if name == "" {
			name = ev.ImportPath
		}
		parts := strings.Split(partial[name]+ev.Output, "\n")
		for _, p := range parts[:len(parts)-1] {
			out = append(out, logLine{name, p})
		}
		if rest := parts[len(parts)-1]; rest != "" {
			if partial[name] == "" {
				open = append(open, name)
			}
			partial[name] = rest
		} else {
			delete(partial, name)
		}
	}
	// A killed run can end in the middle of a line.
	for _, name := range open {
		if rest, ok := partial[name]; ok {
			out = append(out, logLine{name, rest})
			delete(partial, name)
		}
	}
	return out
}
