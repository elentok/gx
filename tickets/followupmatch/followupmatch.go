// Package followupmatch finds the tickets that already cover a failure. It
// lives outside tickets to keep that package under its size limit.
package followupmatch

import (
	"slices"
	"strings"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// MentionsAny reports whether t's title or ## Problem contains any of phrases
// whole, ignoring case.
func MentionsAny(t tickets.Ticket, phrases ...string) bool {
	haystack := strings.ToLower(t.Title + "\n" + schema.Section(t.Body, "Problem"))
	return slices.ContainsFunc(phrases, func(p string) bool {
		return strings.Contains(haystack, strings.ToLower(p))
	})
}
