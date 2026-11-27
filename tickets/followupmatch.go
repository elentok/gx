package tickets

import (
	"slices"
	"strings"

	"github.com/elentok/gx/tickets/schema"
)

// MentionsAny reports whether t's title or ## Problem contains any word of
// query, ignoring case. It is how follow-ups are searched.
func (t Ticket) MentionsAny(query string) bool {
	return t.MatchedWords(query) > 0
}

// MatchedWords counts the distinct words of query that MentionsAny looks for
// and finds.
func (t Ticket) MatchedWords(query string) int {
	haystack := strings.ToLower(t.Title + "\n" + schema.Section(t.Body, "Problem"))
	words := strings.Fields(strings.ToLower(query))
	slices.Sort(words)
	n := 0
	for _, w := range slices.Compact(words) {
		if strings.Contains(haystack, w) {
			n++
		}
	}
	return n
}
