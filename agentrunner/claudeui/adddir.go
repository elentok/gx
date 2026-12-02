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

// parseDirDialog reads a startup dialog that names a directory in the block of
// rows under its title. The id is prefix and a hash of the directory.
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
			part := strings.TrimSpace(next)
			if part == "" && dir != "" {
				break
			}
			dir += part
		}
		if dir != "" {
			sum := sha256.Sum256([]byte(unspaced(dir)))
			return dir, prefix + hex.EncodeToString(sum[:6]), true
		}
	}
	return "", "", false
}

// SameDir reports whether a dialog's Dir can be the directory path. Claude wraps
// a long path over several rows, mid-word or at a space it then drops, so the
// screen does not tell where the spaces were. The dialog id ignores them for the
// same reason: it must not change with the screen width.
func SameDir(dialogDir, path string) bool { return unspaced(dialogDir) == unspaced(path) }

func unspaced(s string) string { return strings.Join(strings.Fields(s), "") }
