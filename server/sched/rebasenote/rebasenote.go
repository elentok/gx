// Package rebasenote stores what a rebased ticket's next launch must learn, and
// runs the WIP-commit undo that comes before every launch.
package rebasenote

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/tickets"
)

// Note is the new base and the files that changed between the old and new
// feature tips (neither holds a WIP commit).
type Note struct {
	NewBase string   `json:"new_base"`
	Files   []string `json:"files"`
}

// Launch is what one launch found: the note, if any, and whether a WIP commit
// was undone. The prompt wording is built from it elsewhere.
type Launch struct {
	Note      *Note
	WipUndone bool
}

// path lives beside the launch note, in the ticket store.
func path(storeDir string, a tickets.Address) string {
	return filepath.Join(storeDir, a.Epic, "launch", a.ID+"-rebase.json")
}

// Write records the rebase of a's branch from oldTip to newTip onto newBase,
// replacing any earlier note. The tips must hold no WIP commit.
func Write(storeDir string, a tickets.Address, repoDir, newBase, oldTip, newTip string) error {
	files, err := git.DiffNames(repoDir, oldTip, newTip)
	if err != nil {
		return fmt.Errorf("rebase note files: %w", err)
	}
	data, err := json.Marshal(Note{NewBase: newBase, Files: files})
	if err != nil {
		return err
	}
	p := path(storeDir, a)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("rebase note dir: %w", err)
	}
	// A rebased branch is no longer a straggler.
	_ = os.Remove(oldBasePath(storeDir, a))
	return os.WriteFile(p, data, 0o644)
}

// Read returns a's note, or nil when it was not rebased.
func Read(storeDir string, a tickets.Address) (*Note, error) {
	data, err := os.ReadFile(path(storeDir, a))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var n Note
	if err := json.Unmarshal(data, &n); err != nil {
		return nil, fmt.Errorf("rebase note: %w", err)
	}
	return &n, nil
}

// Remove drops a's note and stop marker; a missing one is fine. The old-base
// note stays: a launch does not end it.
func Remove(storeDir string, a tickets.Address) {
	_ = os.Remove(path(storeDir, a))
	_ = os.Remove(stoppedPath(storeDir, a))
}

func stoppedPath(storeDir string, a tickets.Address) string {
	return filepath.Join(storeDir, a.Epic, "launch", a.ID+"-stopped")
}

// WriteStopped marks a's ticket as stopped for a rebase, rebased or not, so its
// next launch resumes the session recorded at the stop.
func WriteStopped(storeDir string, a tickets.Address) error {
	p := stoppedPath(storeDir, a)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("stop marker dir: %w", err)
	}
	return os.WriteFile(p, nil, 0o644)
}

// HasStopped reports whether a's ticket was stopped for a rebase.
func HasStopped(storeDir string, a tickets.Address) bool {
	_, err := os.Stat(stoppedPath(storeDir, a))
	return err == nil
}

func oldBasePath(storeDir string, a tickets.Address) string {
	return filepath.Join(storeDir, a.Epic, "launch", a.ID+"-oldbase")
}

// WriteOldBase marks a's branch as a straggler: it kept its old tip and session.
func WriteOldBase(storeDir string, a tickets.Address) error {
	p := oldBasePath(storeDir, a)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("old base note dir: %w", err)
	}
	return os.WriteFile(p, nil, 0o644)
}

// HasOldBase reports whether a's branch is a straggler.
func HasOldBase(storeDir string, a tickets.Address) bool {
	_, err := os.Stat(oldBasePath(storeDir, a))
	return err == nil
}

// OldBaseTickets lists the ids of e's tickets that have an old-base note.
func OldBaseTickets(dirOf func(project string) (string, error), project string, e tickets.Epic) []string {
	dir, err := dirOf(project)
	if err != nil {
		return nil
	}
	var ids []string
	for _, t := range e.Tickets {
		if HasOldBase(dir, tickets.Address{Project: project, Epic: e.Name, ID: t.DisplayNumber()}) {
			ids = append(ids, t.DisplayNumber())
		}
	}
	return ids
}

// RemoveAll drops both notes, for a ticket that finished.
func RemoveAll(storeDir string, a tickets.Address) {
	Remove(storeDir, a)
	_ = os.Remove(oldBasePath(storeDir, a))
}

// BeforeLaunch runs for every launch, resumed, fresh or straggler: it undoes a
// WIP tip in cwd so none reaches the agent or a merge, and reads the note.
func BeforeLaunch(storeDir string, a tickets.Address, cwd string, undoWip bool) (Launch, error) {
	var undone bool
	if undoWip {
		// A project without git (or without a commit) has no WIP commit to undo.
		if _, err := git.RevParse(cwd, "HEAD"); err == nil {
			if undone, err = history.UndoWipCommit(cwd); err != nil {
				return Launch{}, fmt.Errorf("undo wip commit: %w", err)
			}
		}
	}
	note, err := Read(storeDir, a)
	if err != nil {
		return Launch{}, err
	}
	return Launch{Note: note, WipUndone: undone}, nil
}
