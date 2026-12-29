package claudeui

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
)

// DirDialog is a claude startup screen that asks about a directory: "trust this
// folder?" (StartupTrust) or "Adding a new directory" (StartupAddDir).
type DirDialog struct {
	Kind Startup
	Dir  string // the directory it asks about
	// ID hashes the directory, so the same dialog keeps its id across cursor
	// moves.
	ID string
}

// DirDialogNo is the option that quits claude, on both directory dialogs.
const DirDialogNo = "No, exit"

type dirDialogFacts struct {
	titles   []string // the screen titles, one per variant, the directory is read under
	idPrefix string
	yes      string
	paced    bool
}

var dirDialogs = map[Startup]dirDialogFacts{
	StartupTrust:  {titles: []string{"Accessing workspace:", trustV2Title}, idPrefix: "trust-", yes: trustYes},
	StartupAddDir: {titles: []string{addDirTitle}, idPrefix: "adddir-", yes: addDirYes, paced: true},
}

// Yes is the label of the option that accepts the dialog.
func (d DirDialog) Yes() string { return dirDialogs[d.Kind].yes }

// Paced reports whether the dialog needs a fixed wait after every key (see
// StartupAddDir).
func (d DirDialog) Paced() bool { return dirDialogs[d.Kind].paced }

// ParseDirDialog reads a directory dialog off the screen rows. ok is false when
// both anchors of one are not on screen or no directory row follows its title.
// Parsing sends nothing.
func ParseDirDialog(rows []string) (DirDialog, bool) {
	rows = CutPanel(rows)
	kind := ClassifyStartup(Normalize(rows...))
	facts, ok := dirDialogs[kind]
	if !ok {
		return DirDialog{}, false
	}
	// The directory is the block of rows under the title.
	for i, r := range rows {
		if !slices.ContainsFunc(facts.titles, func(title string) bool { return strings.Contains(r, title) }) {
			continue
		}
		var dir string
		for _, next := range rows[i+1:] {
			part := strings.TrimSpace(next)
			if part == "" && dir != "" {
				break
			}
			dir += part
		}
		if dir != "" {
			sum := sha256.Sum256([]byte(unspaced(dir)))
			return DirDialog{Kind: kind, Dir: dir, ID: facts.idPrefix + hex.EncodeToString(sum[:6])}, true
		}
	}
	return DirDialog{}, false
}

// SameDir reports whether a dialog's Dir can be the directory path. Claude wraps
// a long path over several rows, mid-word or at a space it then drops, so the
// screen does not tell where the spaces were. The dialog id ignores them for the
// same reason: it must not change with the screen width.
func SameDir(dialogDir, path string) bool { return unspaced(dialogDir) == unspaced(path) }

func unspaced(s string) string { return strings.Join(strings.Fields(s), "") }
