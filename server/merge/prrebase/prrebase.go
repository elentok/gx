// Package prrebase brings a pull request epic's branch up to date with trunk and
// pushes it, without an agent.
package prrebase

import (
	"errors"
	"fmt"
	"strings"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
)

// ErrPushFailed marks a push that origin did not take. The branch is restored.
var ErrPushFailed = errors.New("push failed")

// ConflictError is a rebase that stopped on a conflict and was aborted. Foreign
// is a conflict with commits others pushed to the epic branch; otherwise the
// conflict is with trunk, and only the rebase onto origin/<trunk> is left.
type ConflictError struct {
	Foreign bool
	Files   []string
}

func (e *ConflictError) Error() string {
	with := "trunk"
	if e.Foreign {
		with = "foreign"
	}
	return fmt.Sprintf("%s conflict in %s", with, strings.Join(e.Files, ", "))
}

// StuckError is a state of the worktree or origin that a retry does not fix.
type StuckError struct{ Reason string }

func (e *StuckError) Error() string { return e.Reason }

func stuck(format string, args ...any) error {
	return &StuckError{Reason: fmt.Sprintf(format, args...)}
}

// Rebase rebases epic, checked out in the worktree dir, onto its origin branch
// and then onto origin/<trunk>, and pushes it. point is the starting point of a
// stacked branch, "" when not stacked. remoteTip is the origin tip of epic that a
// later Push leases on; it is set on every failure after origin was read.
func Rebase(dir, epic, trunk, point string) (remoteTip string, err error) {
	branch, err := git.CurrentBranch(dir)
	if err != nil {
		return "", err
	}
	// A stopped rebase leaves HEAD detached, so this also keeps us off it.
	if branch != epic {
		return "", stuck("worktree %s is on %s, not %s", dir, branch, epic)
	}
	dirty, err := git.UncommittedPaths(dir)
	if err != nil {
		return "", err
	}
	if len(dirty) > 0 {
		return "", stuck("worktree %s has uncommitted changes: %s", dir, strings.Join(dirty, ", "))
	}
	before, _, err := git.Run(dir, nil, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	if err := git.Fetch(dir, "origin"); err != nil {
		return "", err
	}
	remoteTip, err = git.RemoteBranchTip(dir, "origin", epic)
	if err != nil {
		return "", err
	}
	if remoteTip == "" {
		return "", stuck("origin has no branch %s", epic)
	}

	if err := rebaseOrAbort(dir, remoteTip, "", true); err != nil {
		return remoteTip, err
	}
	if point != "" {
		stacked, err := git.IsAncestor(dir, point, "HEAD")
		if err != nil {
			return remoteTip, err
		}
		if !stacked {
			point = ""
		}
	}
	if err := rebaseOrAbort(dir, "origin/"+trunk, point, false); err != nil {
		return remoteTip, err
	}
	return remoteTip, Push(dir, epic, "origin/"+trunk, remoteTip, strings.TrimSpace(before))
}

// Push pushes epic, checked out in dir and rebased onto onto, while origin
// still sits at remoteTip. When it already does, there is nothing to push. A
// failed push returns ErrPushFailed and resets the branch to restoreTo, unless
// the branch gained commits meanwhile: those are never dropped.
func Push(dir, epic, onto, remoteTip, restoreTo string) error {
	head, _, err := git.Run(dir, nil, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if strings.TrimSpace(head) == remoteTip {
		return nil
	}
	pushErr := git.PushBranchForceWithLeaseAt(dir, "origin", epic, remoteTip)
	if pushErr == nil {
		return nil
	}
	err = fmt.Errorf("pushing %s: %w: %w", epic, ErrPushFailed, pushErr)
	if gained(dir, onto, remoteTip, restoreTo) {
		return fmt.Errorf("%w (%s kept: it gained commits)", err, epic)
	}
	// --keep refuses to overwrite changes made since the dirty check.
	if _, _, resetErr := git.Run(dir, nil, "reset", "--keep", restoreTo); resetErr != nil {
		return errors.Join(err, fmt.Errorf("restoring %s to %s: %w", epic, restoreTo, resetErr))
	}
	return err
}

// gained reports whether HEAD holds a commit that rebasing restoreTo and
// remoteTip onto onto does not explain: a rebase keeps author date and subject.
// It reports true on an error too, since keeping the branch loses nothing.
func gained(dir, onto, remoteTip, restoreTo string) bool {
	keys := func(revs ...string) ([]string, error) {
		out, _, err := git.Run(dir, nil, append([]string{"log", "--format=%at %s"}, revs...)...)
		return strings.Split(strings.TrimSpace(out), "\n"), err
	}
	before, err := keys(restoreTo, remoteTip, "^"+onto)
	if err != nil {
		return true
	}
	now, err := keys("HEAD", "^"+restoreTo, "^"+remoteTip, "^"+onto)
	if err != nil {
		return true
	}
	known := map[string]int{"": 1} // an empty log
	for _, k := range before {
		known[k]++
	}
	for _, k := range now {
		if known[k] == 0 {
			return true
		}
		known[k]--
	}
	return false
}

// rebaseOrAbort rebases dir onto onto (only the commits above from, when set). A
// conflict aborts the rebase and returns a *ConflictError.
func rebaseOrAbort(dir, onto, from string, foreign bool) error {
	out, err := git.RebaseOnto(dir, onto, from)
	if err == nil {
		return nil
	}
	if stopped, serr := history.RebaseInProgress(dir); serr != nil || !stopped {
		return fmt.Errorf("rebasing onto %s: %s: %w", onto, strings.TrimSpace(out), errors.Join(err, serr))
	}
	conflict := &ConflictError{Foreign: foreign, Files: git.ConflictedFiles(dir)}
	if err := history.AbortRebase(dir); err != nil {
		return errors.Join(conflict, fmt.Errorf("aborting the rebase: %w", err))
	}
	return conflict
}
