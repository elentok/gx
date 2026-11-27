package tickets

import (
	"strings"

	"github.com/elentok/gx/tickets/schema"
)

// MentionsAny reports whether t's title or ## Problem contains any word of
// query, ignoring case. It is how follow-ups are searched.
func (t Ticket) MentionsAny(query string) bool {
	haystack := strings.ToLower(t.Title + "\n" + schema.Section(t.Body, "Problem"))
	for _, w := range strings.Fields(strings.ToLower(query)) {
		if strings.Contains(haystack, w) {
			return true
		}
	}
	return false
}
