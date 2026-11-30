package brief

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// maxGrepMatches caps the matches LogGrep prints; the rest are counted.
const maxGrepMatches = 50

// logLine is one plain-text line of a log. test is empty outside any test.
type logLine struct{ test, text string }

// LogGrep prints the lines of a go test -json log, or of a `gx check` test.log,
// that contain text, each with its test name. logPath empty means the log of
// the latest failed go-test run in the index. It exits 0 with matches, 1 with
// none and 2 when the log cannot be read.
func LogGrep(dataDir, logPath, text string, w io.Writer) int {
	if logPath == "" {
		entries, err := ReadIndex(dataDir)
		if err != nil {
			return CantRun(w, err.Error())
		}
		for _, e := range slices.Backward(entries) {
			if e.Exit != 0 && e.Tool == (GoTest{}).Name() {
				logPath = e.Log
				break
			}
		}
		if logPath == "" {
			return CantRun(w, "no failed go-test run in the index")
		}
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		return CantRun(w, err.Error())
	}
	var lines []logLine
	if IsCheckLog(data) {
		parseCheckLog(data, func(test, text string) { lines = append(lines, logLine{test, text}) })
	} else {
		lines = goLogLines(data)
	}

	matches := 0
	for _, l := range lines {
		if !strings.Contains(l.text, text) {
			continue
		}
		matches++
		if matches > maxGrepMatches {
			continue
		}
		if r := []rune(l.text); len(r) > maxLineChars {
			l.text = string(r[:maxLineChars-1]) + "…"
		}
		if l.test != "" {
			l.text = l.test + ": " + l.text
		}
		fmt.Fprintln(w, l.text)
	}
	if matches > maxGrepMatches {
		fmt.Fprintf(w, "[%d more matches cut]\n", matches-maxGrepMatches)
	}
	if matches == 0 {
		fmt.Fprintf(w, "no matches for %q\n", text)
	}
	fmt.Fprintln(w, logPath)
	if matches == 0 {
		return ExitFail
	}
	return ExitPass
}

// goLogLines decodes the output events of a -json log into lines. go test
// splits a long line over several events, so the parts of one test are joined up
// to the newline. A line that is not JSON stays as it is.
func goLogLines(data []byte) []logLine {
	var out []logLine
	partial := map[string]string{}
	var open []string // names with a partial line, oldest first
	for _, raw := range bytes.Split(data, []byte("\n")) {
		var ev goTestEvent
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
			name = Unit{Location: ev.Package, Name: ev.Test}.String()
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
