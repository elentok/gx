// Package digestcut shortens tool results in session digests, whatever
// transcript format they came from.
package digestcut

import (
	"fmt"
	"strings"
)

const (
	lineLimit = 30
	charLimit = 4000

	markerQuoteLimit = 80
)

// Result cuts one tool result to digest size. A caller redacts text first: a
// cut can leave half a secret, which no replacer matches.
func Result(text string) string {
	return chars(HeadAndTail(text, lineLimit), charLimit)
}

// Seen remembers the tool results of one digest file, so a repeat can be a
// one-line marker. The zero value has seen nothing. Results are compared by their
// full text, before redaction and cuts.
type Seen struct {
	// results maps a full result to the line that finds its body in the digest.
	results map[string]string
	reads   map[fileRead]bool
}

type fileRead struct{ path, full string }

// Repeat returns a marker when full was seen before. Otherwise it remembers it
// as shown in the digest as shown.
func (s *Seen) Repeat(full, shown string) (string, bool) {
	if start, ok := s.results[full]; ok {
		return "(same output as an earlier result that starts: " + start + ")", true
	}
	// A blank result has no line to point at, and nothing to save.
	if strings.TrimSpace(full) == "" {
		return "", false
	}
	if s.results == nil {
		s.results = map[string]string{}
	}
	start, _, _ := strings.Cut(strings.TrimSpace(shown), "\n")
	if runes := []rune(start); len(runes) > markerQuoteLimit {
		start = string(runes[:markerQuoteLimit])
	}
	s.results[full] = start
	return "", false
}

// RepeatRead returns a marker when this file was read with this body before.
func (s *Seen) RepeatRead(path, full string) (string, bool) {
	key := fileRead{path, full}
	if s.reads[key] {
		return "(same body as the earlier read of " + path + ")", true
	}
	if s.reads == nil {
		s.reads = map[fileRead]bool{}
	}
	s.reads[key] = true
	return "", false
}

// HeadAndTail keeps the first and last limit/2 lines of text and replaces the
// middle with an omitted-lines marker. The end of a result (an error, a test
// summary) is usually what matters, so a head-only cut is not enough.
func HeadAndTail(text string, limit int) string {
	lines := strings.Split(text, "\n")
	if len(lines) <= limit {
		return text
	}
	keep := limit / 2
	omitted := len(lines) - 2*keep
	out := append([]string{}, lines[:keep]...)
	out = append(out, fmt.Sprintf("... (%d lines omitted)", omitted))
	out = append(out, lines[len(lines)-keep:]...)
	return strings.Join(out, "\n")
}

// chars is HeadAndTail by characters, for the few very wide lines.
func chars(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	keep := limit / 2
	return fmt.Sprintf("%s\n... (%d characters omitted)\n%s",
		string(runes[:keep]), len(runes)-2*keep, string(runes[len(runes)-keep:]))
}
