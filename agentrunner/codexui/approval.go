package codexui

import (
	"slices"
	"strings"
)

// The wording of the approval dialog Codex draws with a person as the
// reviewer, as recorded from the real binary.
const (
	approvalTitle = "Would you like to run the following command?"
	approvalYes   = "Yes, proceed"
)

// ReadApproval reads the command of a shell approval dialog off the screen
// rows. It only reports that the dialog is still readable: gx answers no
// dialog through it.
func ReadApproval(rows []string) (command string, ok bool) {
	title := slices.IndexFunc(rows, func(row string) bool { return strings.TrimSpace(row) == approvalTitle })
	if title < 0 {
		return "", false
	}
	for _, row := range rows[title+1:] {
		t := strings.TrimSpace(row)
		if c, found := strings.CutPrefix(t, "$ "); found && command == "" {
			command = c
		}
		if command != "" && strings.Contains(t, approvalYes) {
			return command, true
		}
	}
	return "", false
}
