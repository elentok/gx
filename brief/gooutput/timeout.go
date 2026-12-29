package gooutput

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// TimeoutPanic starts the panic of a `go test` run that passed its -timeout.
const TimeoutPanic = "panic: test timed out"

// runningTest matches a line of the panic's "running tests:" list, such as
// `\t\tTestFoo/sub (1s)`, capturing the name and how long it had run.
var runningTest = regexp.MustCompile(`^\s+(Test\S*|Fuzz\S*|Example\S*) \(([^)]*)`)

// maxStuckOutputLines keeps room in a timeout unit for the project frames.
const maxStuckOutputLines = 5

// Stuck is a test that a timed-out package was still running.
type Stuck struct {
	Test string
	Text []string // timeout line, last output, project frames
}

// StuckTests reads a timed-out package's output, from the panic on; nil when it
// did not time out. clean drops the noise lines of a test's own output.
func StuckTests(lines []string, testOutput map[string][]string, clean func([]string) []string) []Stuck {
	if len(lines) == 0 {
		return nil
	}
	var names, ran []string
	inList := false
	for _, l := range lines[1:] {
		if strings.TrimSpace(l) == "running tests:" {
			inList = true
			continue
		}
		if m := runningTest.FindStringSubmatch(l); inList && m != nil {
			names, ran = append(names, m[1]), append(ran, m[2])
		} else if inList {
			break
		}
	}
	// Each goroutine is a block of lines that starts with "goroutine N [".
	var blocks [][]string
	for _, l := range lines {
		if strings.HasPrefix(l, "goroutine ") {
			blocks = append(blocks, nil)
		}
		if len(blocks) > 0 {
			blocks[len(blocks)-1] = append(blocks[len(blocks)-1], l)
		}
	}
	var stuck []Stuck
	for i, t := range names {
		top, _, _ := strings.Cut(t, "/")
		// The panic stays first: the report keys on it to keep the unit whole.
		text := append([]string{lines[0]}, shortRunNote(lines[0], ran[i])...)
		text = append(text, lastOwnOutput(testOutput[t], clean)...)
		for _, b := range blocks {
			if !slices.ContainsFunc(b, func(l string) bool { return strings.Contains(l, "."+top+"(") }) {
				continue
			}
			text = append(text, ProjectFrames(b)...)
		}
		stuck = append(stuck, Stuck{Test: t, Text: text})
	}
	return stuck
}

// shortRunNote says that a test listed by the panic is likely not the hung one,
// when it had run under half the limit; nil otherwise, or when either duration
// cannot be read.
func shortRunNote(panicLine, ran string) []string {
	limit := strings.TrimPrefix(panicLine, TimeoutPanic+" after ")
	timeout, limitErr := time.ParseDuration(limit)
	elapsed, err := time.ParseDuration(ran)
	if limitErr != nil || err != nil || elapsed >= timeout/2 {
		return nil
	}
	return []string{fmt.Sprintf("this test had run only %s: the package as a whole exceeded -timeout (%s), so the test is likely not hung", ran, limit)}
}

// lastOwnOutput is the end of what a stuck test printed before the panic.
func lastOwnOutput(lines []string, clean func([]string) []string) []string {
	if i := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, TimeoutPanic) }); i >= 0 {
		lines = lines[:i]
	}
	lines = slices.DeleteFunc(clean(lines), func(l string) bool { return strings.TrimSpace(l) == "" })
	return lines[max(0, len(lines)-maxStuckOutputLines):]
}
