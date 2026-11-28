package brief

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/elentok/gx/git"
)

// ErrDirNotOnBase is AddBase's error when the base lacks the caller's directory.
var ErrDirNotOnBase = errors.New("does not exist on the base")

// Base is a throwaway checkout of the commit a branch left its target at.
type Base struct {
	// Dir is the caller's directory inside the checkout.
	Dir string
	// Commit is the short hash of the checked out commit.
	Commit string
	// Remove deletes the checkout.
	Remove func() error
}

// AddBase checks out `git merge-base ref HEAD` of dir's repo into a new temp
// directory. The caller's uncommitted changes are not in it.
func AddBase(dir, ref string) (Base, error) {
	commit, err := git.MergeBase(dir, ref, "HEAD")
	if err != nil {
		return Base{}, fmt.Errorf("no merge base of %s and HEAD: %v", ref, err)
	}
	short, err := git.ShortHash(dir, commit)
	if err != nil {
		return Base{}, err
	}
	top, err := git.Toplevel(dir)
	if err != nil {
		return Base{}, err
	}
	// git prints the top level with symlinks resolved.
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return Base{}, err
	}
	sub, err := filepath.Rel(top, resolved)
	if err != nil {
		return Base{}, err
	}
	tmp, err := os.MkdirTemp("", "gx-brief-base-*")
	if err != nil {
		return Base{}, err
	}
	tree := filepath.Join(tmp, "tree")
	if err := git.AddScratchWorktree(top, tree, commit); err != nil {
		return Base{}, errors.Join(fmt.Errorf("cannot add the base worktree: %v", err), os.RemoveAll(tmp))
	}
	b := Base{Dir: filepath.Join(tree, sub), Commit: short, Remove: func() error {
		err := git.RemoveWorktree(git.Repo{Root: top}, tree, true)
		return errors.Join(err, os.RemoveAll(tmp))
	}}
	if info, err := os.Stat(b.Dir); err != nil || !info.IsDir() {
		return Base{}, errors.Join(fmt.Errorf("%s %w %s", sub, ErrDirNotOnBase, short), b.Remove())
	}
	return b, nil
}
