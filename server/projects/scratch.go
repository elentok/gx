package projects

import (
	"os"
	"path/filepath"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/migrations"
	"github.com/elentok/gx/tickets/ticketmigrate"
)

// ScratchWorkspace is the scratch project's working area: beside the ticket
// store, not inside it, so the store's git repo never sees it.
func ScratchWorkspace(ticketStore string) string {
	return filepath.Join(filepath.Dir(filepath.Clean(ticketStore)), ScratchProject)
}

// ScratchSubdir is where one scratch ticket runs.
func ScratchSubdir(ticketStore, epic string) string {
	return filepath.Join(ScratchWorkspace(ticketStore), epic)
}

// InScratchWorkspace reports whether dir is the scratch workspace or below it.
// Symlinks are resolved, so a link that leaves the workspace is outside it. A
// path that does not resolve is outside too.
func InScratchWorkspace(ticketStore, dir string) bool {
	if ticketStore == "" {
		return false
	}
	workspace, errW := filepath.EvalSymlinks(ScratchWorkspace(ticketStore))
	resolved, errD := filepath.EvalSymlinks(dir)
	if errW != nil || errD != nil {
		return false
	}
	rel, err := filepath.Rel(workspace, resolved)
	return err == nil && filepath.IsLocal(rel)
}

// PruneScratchWorkspace deletes the subdirs of tickets that have left the
// scratch project, which is what archiving one does.
func PruneScratchWorkspace(ticketStore string) error {
	workspace := ScratchWorkspace(ticketStore)
	entries, err := os.ReadDir(workspace)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(filepath.Join(ticketStore, ScratchProject, e.Name())); err == nil {
			continue
		}
		if err := os.RemoveAll(filepath.Join(workspace, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

// EnsureScratchProject registers the built-in scratch project (idempotent).
func EnsureScratchProject(ticketStore string) error {
	workspace := ScratchWorkspace(ticketStore)
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		return err
	}
	dir := filepath.Join(ticketStore, ScratchProject)
	_, statErr := os.Stat(filepath.Join(dir, config.ProjectFileName))
	isNew := os.IsNotExist(statErr)
	name, vcs := ScratchProject, config.VCSNone
	if err := ticketmigrate.WriteProjectFile(dir, config.ProjectFile{Name: &name, Repo: &workspace, VCS: &vcs}); err != nil {
		return err
	}
	if isNew {
		return migrations.WriteFullApplied(dir)
	}
	return nil
}
