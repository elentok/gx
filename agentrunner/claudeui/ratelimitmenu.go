package claudeui

import (
	"slices"
	"strings"
)

const (
	rateLimitMenuQuestion = "What do you want to do?"
	rateLimitMenuWait     = "Stop and wait for limit to reset"
	rateLimitMenuFooter   = "Esc to cancel"
)

// ParseRateLimitMenu reports whether claude's /rate-limit-options dialog is at
// the bottom of the visible screen rows. Nothing but the footer may follow its
// options, so a copy quoted in the conversation, with the input box below it,
// does not match.
func ParseRateLimitMenu(rows []string) bool {
	rows = CutPanel(rows)
	for i := len(rows) - 1; i >= 0; i-- {
		if strings.TrimSpace(rows[i]) != rateLimitMenuQuestion {
			continue
		}
		below := rows[i+1:]
		options, _ := readOptions(below)
		return strings.HasSuffix(Normalize(below...), rateLimitMenuFooter) &&
			slices.ContainsFunc(options, func(o string) bool { return strings.HasPrefix(o, rateLimitMenuWait) })
	}
	return false
}
