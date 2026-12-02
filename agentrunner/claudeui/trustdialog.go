package claudeui

// TrustDialog is claude's "trust this folder?" screen.
type TrustDialog struct {
	Dir string // the folder it asks about
	// ID hashes the folder, so the same dialog keeps its id across cursor moves.
	ID string
}

const trustTitle = "Accessing workspace:"

// ParseTrustDialog reads the trust dialog off the screen rows. ok is false when
// both anchors are not on screen or no folder row follows the title. Parsing
// sends nothing.
func ParseTrustDialog(rows []string) (TrustDialog, bool) {
	dir, id, ok := parseDirDialog(rows, StartupTrust, trustTitle, "trust-")
	return TrustDialog{Dir: dir, ID: id}, ok
}
