package schema

import (
	"strings"
	"unicode"
)

// OutsideTextLine renders text from outside gx as the one line "- label: value",
// with value cut to maxRunes runes. The line starts with the label, so the value
// cannot open a heading, a section, a code fence or a dedupe line.
func OutsideTextLine(label, value string, maxRunes int) string {
	if runes := []rune(value); len(runes) > maxRunes {
		value = string(runes[:max(maxRunes, 0)])
	}
	return "- " + OneLine(label) + ": " + OneLine(value)
}

// OneLine turns every line break and control character into a space.
func OneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == ' ' || r == ' ' {
			return ' '
		}
		return r
	}, s)
}
