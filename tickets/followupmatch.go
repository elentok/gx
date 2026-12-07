package tickets

import (
	"slices"
	"strings"

	"github.com/elentok/gx/tickets/schema"
)

// MentionsAny reports whether t's title or ## Problem contains any of phrases
// whole, ignoring case.
func (t Ticket) MentionsAny(phrases ...string) bool {
	haystack := strings.ToLower(t.Title + "\n" + schema.Section(t.Body, "Problem"))
	return slices.ContainsFunc(phrases, func(p string) bool {
		return strings.Contains(haystack, strings.ToLower(p))
	})
}
