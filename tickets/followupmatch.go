package tickets

import (
	"slices"
	"strings"

	"github.com/elentok/gx/tickets/schema"
)

// MentionsAny reports whether t's title or ## Problem contains any of phrases
// whole, ignoring case. It is how follow-ups are searched.
func (t Ticket) MentionsAny(phrases ...string) bool {
	haystack := strings.ToLower(t.Title + "\n" + schema.Section(t.Body, "Problem"))
	return slices.ContainsFunc(phrases, func(p string) bool {
		return strings.Contains(haystack, strings.ToLower(p))
	})
}

// MatchedWords counts the distinct words of query that MentionsAny finds.
func (t Ticket) MatchedWords(query string) int {
	words := strings.Fields(strings.ToLower(query))
	slices.Sort(words)
	n := 0
	for _, w := range slices.Compact(words) {
		if t.MentionsAny(w) {
			n++
		}
	}
	return n
}
