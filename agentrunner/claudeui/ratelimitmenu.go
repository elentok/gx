package claudeui

import (
	"regexp"
	"slices"
	"strings"
)

// rateLimitMenuBackgroundLine is the one line claude may draw under the footer
// while background updates wait: "Background update waiting while this panel is
// open", or "4 background updates waiting ...". Any other trailing text still
// means the menu is not the bottom of the screen.
var rateLimitMenuBackgroundLine = regexp.MustCompile(`(?i) (?:\d+ )?background updates? waiting while this panel is open$`)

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
		text := rateLimitMenuBackgroundLine.ReplaceAllString(Normalize(below...), "")
		return strings.HasSuffix(text, rateLimitMenuFooter) &&
			slices.ContainsFunc(options, func(o string) bool { return strings.HasPrefix(o, rateLimitMenuWait) })
	}
	return false
}
