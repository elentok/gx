package sched

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/sched/notefiles"
	"github.com/elentok/gx/server/sched/rebasenote"
	"github.com/elentok/gx/tickets"
)

// applyLaunchNote stores note for the launch of a. A non-empty note is
// rewritten to its file. Claude gets a per-launch prompt file in place of the
// shared one, returned in the args. Codex has no prompt-file flag, so it gets
// the note file path back, for the runner to name in its developer
// instructions. An empty note removes any stale files and changes nothing.
func (l *Launcher) applyLaunchNote(a tickets.Address, note string, codex bool, args []string) (newArgs []string, noteFile string, err error) {
	dir, err := l.Projects.Dir(a.Project)
	if err != nil {
		return nil, "", err
	}
	files := notefiles.LaunchNoteFiles(dir, a)
	if note == "" {
		files.Remove()
		return args, "", nil
	}
	if err := os.MkdirAll(filepath.Dir(files.Note), 0o755); err != nil {
		return nil, "", fmt.Errorf("launch note dir: %w", err)
	}
	if err := os.WriteFile(files.Note, []byte(note+"\n"), 0o644); err != nil {
		return nil, "", fmt.Errorf("write launch note: %w", err)
	}
	if codex {
		return args, files.Note, nil
	}
	if err := os.WriteFile(files.Prompt, []byte(harness.GXLoopPromptWithNote(files.Note)), 0o644); err != nil {
		return nil, "", fmt.Errorf("write launch prompt: %w", err)
	}
	return harness.WithPromptFile(args, files.Prompt), "", nil
}

// removeLaunchNote drops a closed ticket's note files.
func (l *Launcher) removeLaunchNote(a tickets.Address) {
	if dir, err := l.Projects.Dir(a.Project); err == nil {
		notefiles.LaunchNoteFiles(dir, a).Remove()
		rebasenote.RemoveAll(dir, a)
	}
}
