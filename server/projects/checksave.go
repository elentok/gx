package projects

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets/ticketgit"
	"github.com/elentok/gx/tickets/ticketmigrate"
)

func refuseSave(reason, msg string) (wire.SaveChecksResult, error) {
	return wire.SaveChecksResult{Refused: true, Reason: reason, Message: msg}, nil
}

func (c *Checks) Save(req wire.SaveChecksRequest) (wire.SaveChecksResult, error) {
	dir, err := c.projects.Dir(req.Project)
	if err != nil {
		return refuseSave(wire.ReasonUnknownProject, "no project named "+req.Project)
	}
	if len(req.Checks) == 0 {
		return refuseSave(wire.ReasonInvalidChecks, "checks is required")
	}
	if _, err := check.ParseConfig(req.Checks); err != nil {
		return refuseSave(wire.ReasonInvalidChecks, err.Error())
	}
	pf, err := config.ReadProjectFile(dir)
	if err != nil {
		return wire.SaveChecksResult{}, err
	}
	switch req.Target {
	case wire.SaveTargetProjectJSON:
		res, err := saveChecksToProjectJSON(dir, pf, req)
		if err != nil {
			// The write may have changed the file before it failed.
			c.projects.cache().Invalidate()
			return res, err
		}
		changed(c.projects)
		return res, nil
	case wire.SaveTargetRepo:
		if pf.VCS != nil && *pf.VCS == config.VCSNone {
			return refuseSave(wire.ReasonVCSNone, req.Project+" has no VCS; save to project.json")
		}
		res, err := c.SaveToRepo(dir, req)
		if err == nil && !res.Refused {
			changed(c.projects)
		}
		return res, err
	}
	return refuseSave(wire.ReasonBadTarget, "target must be "+wire.SaveTargetRepo+" or "+wire.SaveTargetProjectJSON)
}

func saveChecksToProjectJSON(dir string, pf config.ProjectFile, req wire.SaveChecksRequest) (wire.SaveChecksResult, error) {
	pf.Checks = req.Checks
	if err := ticketmigrate.WriteProjectFile(dir, pf); err != nil {
		return wire.SaveChecksResult{}, err
	}
	return wire.SaveChecksResult{Project: req.Project, Target: req.Target, Path: filepath.Join(dir, config.ProjectFileName)}, nil
}

func (c *Checks) SaveToRepo(dir string, req wire.SaveChecksRequest) (wire.SaveChecksResult, error) {
	root := ticketgit.TrunkCheckout(c.cfg().TicketStore, req.Project)
	repo := ticketgit.ProjectRepoRoot(c.cfg().TicketStore, req.Project)
	if root == "" || repo == "" {
		return refuseSave(wire.ReasonNoTrunk, req.Project+" has no trunk checkout")
	}
	trunk, err := ticketgit.Trunk(dir, repo)
	if err != nil {
		return refuseSave(wire.ReasonNoTrunk, err.Error())
	}
	defer c.guards.Trunks.Lock(repo, trunk)()

	branch, err := git.CurrentBranch(root)
	if err != nil {
		return refuseSave(wire.ReasonWrongBranch, "cannot read the branch of "+root+": "+err.Error())
	}
	if branch != trunk {
		return refuseSave(wire.ReasonWrongBranch, root+" is on "+branch+", not "+trunk)
	}
	var dirty []string
	for _, path := range []string{check.MainConfigPath, check.LegacyChecksPath} {
		status, _, err := git.Run(root, git.NonInteractiveEnv(), "status", "--porcelain", "--", path)
		if err != nil {
			return refuseSave(wire.ReasonCommitFailed, err.Error())
		}
		if status != "" {
			dirty = append(dirty, path)
		}
	}
	if len(dirty) > 0 {
		return refuseSave(wire.ReasonDirtyChecks, "uncommitted changes to "+strings.Join(dirty, " and ")+" in "+root)
	}

	sha, err := commitRepoChecks(root, req.Checks)
	var ce *commitError
	var invalid *invalidMainError
	switch {
	case errors.As(err, &ce):
		return refuseSave(wire.ReasonCommitFailed, ce.Error())
	case errors.As(err, &invalid):
		return refuseSave(wire.ReasonInvalidChecks, invalid.Error())
	case err != nil:
		return wire.SaveChecksResult{}, err
	}
	return wire.SaveChecksResult{Project: req.Project, Target: req.Target, Trunk: trunk, Commit: sha}, nil
}

// commitError is a git failure while committing the checks, which the save
// reports as a refusal rather than a server error.
type commitError struct{ err error }

func (e *commitError) Error() string { return e.err.Error() }
func (e *commitError) Unwrap() error { return e.err }

// invalidMainError is a main file the save cannot add the checks to.
type invalidMainError struct{ err error }

func (e *invalidMainError) Error() string { return e.err.Error() }
func (e *invalidMainError) Unwrap() error { return e.err }

// repoFile is a checks file as it was before a save; prev is nil when it did
// not exist.
type repoFile struct {
	path string
	prev []byte
}

func readRepoFile(root, path string) (repoFile, error) {
	data, err := os.ReadFile(filepath.Join(root, path))
	if errors.Is(err, os.ErrNotExist) {
		return repoFile{path: path}, nil
	}
	if err == nil && data == nil {
		data = []byte{}
	}
	return repoFile{path: path, prev: data}, err
}

func (f repoFile) restore(root string) {
	file := filepath.Join(root, f.path)
	if f.prev == nil {
		_ = os.Remove(file)
		return
	}
	_ = os.WriteFile(file, f.prev, 0o644)
}

// commitRepoChecks writes checks to the main file in root, deletes the old
// checks file, and commits both changes at once. It returns an empty sha when
// there is nothing to change. A failed add or commit restores the files and the
// index and returns a *commitError.
func commitRepoChecks(root string, checks []byte) (sha string, err error) {
	main, err := readRepoFile(root, check.MainConfigPath)
	if err != nil {
		return "", err
	}
	legacy, err := readRepoFile(root, check.LegacyChecksPath)
	if err != nil {
		return "", err
	}
	body, changed, err := check.MainFileWithChecks(main.prev, checks)
	if err != nil {
		return "", &invalidMainError{err}
	}
	if !changed && legacy.prev == nil {
		return "", nil
	}

	env := git.NonInteractiveEnv()
	files, paths := []repoFile{main}, []string{main.path}
	if legacy.prev != nil {
		files = append(files, legacy)
		// git refuses a pathspec for an ignored file it never tracked.
		if _, _, err := git.Run(root, env, "ls-files", "--error-unmatch", "--", legacy.path); err == nil {
			paths = append(paths, legacy.path)
		}
	}
	rollback := func() {
		_, _, _ = git.Run(root, env, append([]string{"reset", "-q", "--"}, paths...)...)
		for _, f := range files {
			f.restore(root)
		}
	}

	mainFile := filepath.Join(root, main.path)
	if err := os.MkdirAll(filepath.Dir(mainFile), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(mainFile, body, 0o644); err != nil {
		return "", err
	}
	if legacy.prev != nil {
		if err := os.Remove(filepath.Join(root, legacy.path)); err != nil {
			rollback()
			return "", err
		}
	}
	for _, args := range [][]string{
		{"add", "-A"},
		{"commit", "-q", "--only", "-m", "Save gx check config"},
	} {
		if _, _, err := git.Run(root, env, append(append(args, "--"), paths...)...); err != nil {
			rollback()
			return "", &commitError{err}
		}
	}
	sha, _, err = git.Run(root, env, "rev-parse", "--short", "HEAD")
	return sha, err
}
