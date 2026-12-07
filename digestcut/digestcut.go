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
)

// Result cuts one tool result to digest size. A caller redacts text first: a
// cut can leave half a secret, which no replacer matches.
func Result(text string) string {
	return chars(HeadAndTail(text, lineLimit), charLimit)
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
