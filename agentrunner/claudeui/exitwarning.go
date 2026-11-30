package claudeui

import (
	"slices"
	"strings"
)

// ExitWarning reports whether rows show claude's warning that one more Ctrl+C
// quits it. It matches the start of a row only, so a transcript line that quotes
// the warning does not count.
func ExitWarning(rows []string) bool {
	return slices.ContainsFunc(rows, func(row string) bool {
		return strings.HasPrefix(strings.TrimSpace(row), "Press Ctrl-C again to exit")
	})
}
