package basetree

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/elentok/gx/git"
)

const (
	tempPrefix = "gx-brief-base-"
	lockName   = "lock"
	// staleAge is how old a checkout without a lock file must be to count as
	// abandoned: such a checkout may come from a gx that did not lock yet.
	staleAge = 24 * time.Hour
)

// lockDir takes the exclusive lock a run holds for the life of its checkout.
// The returned file releases it on Close.
func lockDir(tmp string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(tmp, lockName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return f, nil
}

// sweep removes the base checkouts of dir's repo that no run owns any more and
// prints one line for each. It is best effort: a failure leaves the checkout.
func sweep(dir string, log io.Writer) {
	top, err := git.Toplevel(dir)
	if err != nil {
		return
	}
	repo := git.Repo{Root: top}
	trees, err := git.ListWorktrees(repo)
	if err != nil {
		return
	}
	for _, wt := range trees {
		tmp := filepath.Dir(wt.Path)
		if filepath.Base(wt.Path) != "tree" || !strings.HasPrefix(filepath.Base(tmp), tempPrefix) {
			continue
		}
		release, abandoned := abandonedTmp(tmp)
		if !abandoned {
			continue
		}
		if err := removeAbandoned(repo, wt); err == nil {
			_ = os.RemoveAll(tmp)
			fmt.Fprintf(log, "removed the abandoned base checkout %s\n", wt.Path)
		}
		release()
	}
}

// removeAbandoned unregisters wt. A kill during a removal can leave the checkout
// without its .git file, which git refuses to remove. git does unregister a
// checkout that is gone altogether, so delete it and ask again: unlike
// `git worktree prune`, that touches no other worktree.
func removeAbandoned(repo git.Repo, wt git.Worktree) error {
	err := git.RemoveWorktree(repo, wt.Path, true)
	if err == nil || wt.IsLocked {
		return err
	}
	if _, statErr := os.Stat(filepath.Join(wt.Path, ".git")); !errors.Is(statErr, os.ErrNotExist) {
		return err
	}
	if err := os.RemoveAll(wt.Path); err != nil {
		return err
	}
	return git.RemoveWorktree(repo, wt.Path, true)
}

// abandonedTmp reports whether no run owns the checkout in tmp. When it does
// report true, the lock stays held until release is called.
func abandonedTmp(tmp string) (release func(), abandoned bool) {
	none := func() {}
	f, err := os.OpenFile(filepath.Join(tmp, lockName), os.O_RDWR, 0)
	if errors.Is(err, os.ErrNotExist) {
		info, err := os.Stat(tmp)
		return none, err == nil && time.Since(info.ModTime()) > staleAge
	}
	if err != nil {
		return none, false
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return none, false
	}
	return func() { _ = f.Close() }, true
}
