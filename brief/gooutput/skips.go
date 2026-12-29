// Package gooutput reads pieces of `go test` output: skipped tests and why they
// skipped, and the project frames of a goroutine dump.
package gooutput

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// LogPrefix is the file and line `go test` writes before a t.Log or t.Skip message.
var LogPrefix = regexp.MustCompile(`^[\w.-]+\.go:\d+: `)

// Skip is one skipped test.
type Skip struct{ Pkg, Name, Message string }

// NewSkip reads the message from the test's output, which must be free of server
// log noise: the last file.go:NN: line, as earlier ones are t.Log lines.
func NewSkip(pkg, name string, output []string) Skip {
	for _, l := range slices.Backward(output) {
		l = strings.TrimSpace(l)
		if prefix := LogPrefix.FindString(l); prefix != "" {
			return Skip{pkg, name, l[len(prefix):]}
		}
	}
	return Skip{Pkg: pkg, Name: name}
}

// SkipNote is the count a report's first line carries, empty without skips.
func SkipNote(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf(", %d skipped", n)
}

// SkipLines gives one unindented line per package and message, naming at most
// limit tests, and counts the tests it left out. Unindented, so the gx check log
// parser reads no failure from them.
func SkipLines(skips []Skip, limit int) (lines []string, more int) {
	type reason struct{ pkg, message string }
	var order []reason
	names := map[reason][]string{}
	seen := map[Skip]bool{}
	for _, s := range skips {
		// -count=N skips a test N times.
		if seen[s] {
			continue
		}
		seen[s] = true
		if len(seen) > limit {
			more++
			continue
		}
		r := reason{s.Pkg, s.Message}
		if names[r] == nil {
			order = append(order, r)
		}
		names[r] = append(names[r], s.Name)
	}
	for _, r := range order {
		line := "skipped: " + r.pkg + ": " + strings.Join(names[r], ", ")
		if r.message != "" {
			line += ": " + r.message
		}
		lines = append(lines, line)
	}
	return lines, more
}
