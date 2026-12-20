package history

import (
	"strings"

	"github.com/elentok/gx/git/internal/run"
)

const wipTrailerKey = "Ralph-Loop-Wip"

// TipIsWip reports whether the tip commit carries the Ralph-Loop-Wip trailer.
func TipIsWip(dir string) (bool, error) {
	out, _, err := run.Exec(dir, []string{"log", "-1", "--format=%(trailers:key=" + wipTrailerKey + ",valueonly)", "HEAD"})
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) != "", nil
}

// MakeWipCommit stages everything and commits it with the Ralph-Loop-Wip
// trailer. The commit is made even on a clean worktree (empty), so UndoWipCommit
// always has one to remove. A clean worktree under a WIP tip is reused.
func MakeWipCommit(dir string) error {
	if _, _, err := run.Exec(dir, []string{"add", "-A"}); err != nil {
		return err
	}
	status, _, err := run.Exec(dir, []string{"status", "--porcelain"})
	if err != nil {
		return err
	}
	if strings.TrimSpace(status) == "" {
		if wip, err := TipIsWip(dir); err != nil || wip {
			return err
		}
	}
	_, _, err = run.Exec(dir, []string{"commit", "--allow-empty", "--no-verify", "-m", "WIP", "--trailer", wipTrailerKey + ": 1"})
	return err
}

// ResetHard moves the branch checked out in dir, and its files, to sha.
func ResetHard(dir, sha string) error {
	_, _, err := run.Exec(dir, []string{"reset", "--hard", sha})
	return err
}

// UndoWipCommit removes the tip commit with a soft reset when it carries the
// Ralph-Loop-Wip trailer, keeping its edits staged. It reports whether a commit
// was removed; a tip without the trailer is never touched.
func UndoWipCommit(dir string) (bool, error) {
	wip, err := TipIsWip(dir)
	if err != nil || !wip {
		return false, err
	}
	if _, _, err := run.Exec(dir, []string{"reset", "--soft", "HEAD~1"}); err != nil {
		return false, err
	}
	return true, nil
}
