package claudeui

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// AddDirDialog is claude's "Adding a new directory" screen.
type AddDirDialog struct {
	Dir string // the directory it asks about
	// ID hashes the directory, so the same dialog keeps its id across cursor
	// moves.
	ID string
}

// ParseAddDirDialog reads the add-directory dialog off the screen rows. ok is
// false when both anchors are not on screen or no directory row follows the
// title. Parsing sends nothing.
func ParseAddDirDialog(rows []string) (AddDirDialog, bool) {
	dir, id, ok := parseDirDialog(rows, StartupAddDir, addDirTitle, "adddir-")
	return AddDirDialog{Dir: dir, ID: id}, ok
}

// parseDirDialog reads a startup dialog that names a directory on the first
// non-blank row under its title. The id is prefix and a hash of the directory.
func parseDirDialog(rows []string, kind Startup, title, prefix string) (dir, id string, ok bool) {
	rows = CutPanel(rows)
	if ClassifyStartup(Normalize(rows...)) != kind {
		return "", "", false
	}
	for i, r := range rows {
		if !strings.Contains(r, title) {
			continue
		}
		for _, next := range rows[i+1:] {
			if dir := strings.TrimSpace(next); dir != "" {
				sum := sha256.Sum256([]byte(dir))
				return dir, prefix + hex.EncodeToString(sum[:6]), true
			}
		}
	}
	return "", "", false
}
