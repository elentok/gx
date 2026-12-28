// Package notefiles names and removes the files of a ticket's launch note.
package notefiles

import (
	"os"
	"path/filepath"

	"github.com/elentok/gx/tickets"
)

// NoteFiles are the two files of one ticket's launch note, in the ticket store
// beside the epic and outside every worktree: the note text, and the Claude
// prompt file that sends the agent to it.
type NoteFiles struct{ Note, Prompt string }

// LaunchNoteFiles names a's note files in the project's store folder.
func LaunchNoteFiles(storeDir string, a tickets.Address) NoteFiles {
	dir := filepath.Join(storeDir, a.Epic, "launch")
	return NoteFiles{Note: filepath.Join(dir, a.ID+"-note.md"), Prompt: filepath.Join(dir, a.ID+"-prompt.md")}
}

// Remove deletes both files; a missing one is fine.
func (f NoteFiles) Remove() {
	_ = os.Remove(f.Note)
	_ = os.Remove(f.Prompt)
}
