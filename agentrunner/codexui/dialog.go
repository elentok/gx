// Package codexui reads Codex's dialogs off the screen.
package codexui

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/elentok/gx/agentrunner/claudeui"
)

// The wording and the keys of the shell command approval, as recorded from the
// real binary. They live here only, so the live smoke checklist and
// `gx codex doctor` re-check one place.
const (
	// Title is the line that opens the dialog.
	Title       = "Would you like to run the following command?"
	approvalYes = "1. Yes, proceed"
	// AllowKey approves. DenyKey cancels, and the model then waits for a prompt.
	AllowKey = "y"
	DenyKey  = "\x1b"
)

// Dialog is a parsed approval dialog. The zero value means the rows show none
// that gx can read.
type Dialog struct {
	Header     string // Title
	Body       string // normalized rows between the title and the options
	Approvable bool
	// ID is a hash of Header and Body. Empty unless Approvable.
	ID string
}

// ParseDialog reads the shell command approval off the screen rows. Any other
// dialog, or one still missing its title, command or first option, reads as
// none: gx never approves a screen it cannot read.
func ParseDialog(rows []string) Dialog {
	// The live dialog is the lowest one on the screen.
	title := -1
	for i, row := range rows {
		if strings.TrimSpace(row) == Title {
			title = i
		}
	}
	if title < 0 {
		return Dialog{}
	}
	rows = rows[title+1:]
	// The last match, so a command that quotes the option stays whole in Body.
	options := -1
	for i, row := range rows {
		if strings.HasPrefix(strings.TrimLeft(row, " ›"), approvalYes) {
			options = i
		}
	}
	if options < 0 || !hasCommand(rows[:options]) {
		return Dialog{}
	}
	d := Dialog{Header: Title, Body: claudeui.Normalize(rows[:options]...), Approvable: true}
	sum := sha256.Sum256([]byte(d.Header + "\n" + d.Body))
	d.ID = hex.EncodeToString(sum[:8])
	return d
}

func hasCommand(rows []string) bool {
	for _, row := range rows {
		if strings.HasPrefix(strings.TrimSpace(row), "$ ") {
			return true
		}
	}
	return false
}
