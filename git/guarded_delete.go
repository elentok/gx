package git

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/git/internal/run"
)

// DeleteBranchAt deletes a local branch and its config section, only when the
// branch is still at tip and no checkout holds it. The caller holds the
// worktree lock, so no checkout changes between the check and the delete.
func DeleteBranchAt(repo Repo, name, tip string) error {
	// git reads an empty old value as "do not check".
	if tip == "" {
		return fmt.Errorf("cannot delete branch %q: no checked commit", name)
	}
	holder, err := branchHolder(repo, name)
	if err != nil {
		return fmt.Errorf("cannot delete branch %q: %w", name, err)
	}
	if holder != "" {
		return fmt.Errorf("cannot delete branch %q: %s holds it", name, holder)
	}
	// update-ref, not `git branch -D`, because only it compares the tip.
	if _, _, err := run.Exec(repo.Root, []string{"update-ref", "--no-deref", "-d", "refs/heads/" + name, tip}); err != nil {
		return err
	}
	section := "branch." + name
	// --remove-section fails on a branch that has no section.
	if run.AllowFail(repo.Root, []string{"config", "--local", "--name-only", "--get-regexp", `^` + regexp.QuoteMeta(section) + `\.[^.]+$`}) == "" {
		return nil
	}
	_, _, err = run.Exec(repo.Root, []string{"config", "--local", "--remove-section", section})
	return err
}

// branchHolder names the checkout that has the branch checked out, or whose
// rebase or bisect will return to it, and is "" when none does. It reads git's
// own per-worktree files, since a record whose folder is gone still counts and
// `git worktree list` reports no rebase or bisect.
func branchHolder(repo Repo, name string) (string, error) {
	_, commonDir, err := GitDirs(repo.Root)
	if err != nil {
		return "", err
	}
	// The listing also knows the checked-out branch under ref storage that keeps
	// no HEAD file.
	worktrees, err := ListWorktrees(repo)
	if err != nil {
		return "", err
	}
	for _, wt := range worktrees {
		if !wt.IsBare && wt.Branch == name {
			return "the worktree at " + wt.Path, nil
		}
	}

	records, err := os.ReadDir(filepath.Join(commonDir, "worktrees"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	dirs := []string{commonDir}
	for _, r := range records {
		dirs = append(dirs, filepath.Join(commonDir, "worktrees", r.Name()))
	}
	// A bare repo has no checkout, and git itself lets its HEAD branch go.
	bare := run.AllowFail(commonDir, []string{"config", "--bool", "core.bare"}) == "true"
	for i, dir := range dirs {
		held, err := dirHolds(dir, name, i == 0 && bare)
		if err != nil {
			return "", err
		}
		if held {
			return "the git dir " + dir, nil
		}
	}
	return "", nil
}

// dirHolds reports whether the git dir of one checkout holds the branch.
func dirHolds(gitDir, name string, skipHead bool) (bool, error) {
	ref := "refs/heads/" + name
	// BISECT_START names the branch without its prefix.
	files := map[string]string{
		"rebase-merge/head-name":   ref,
		"rebase-apply/head-name":   ref,
		"rebase-merge/update-refs": ref,
		"BISECT_START":             name,
	}
	if !skipHead {
		files["HEAD"] = "ref: " + ref
	}
	for file, want := range files {
		content, err := os.ReadFile(filepath.Join(gitDir, file))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, err
		}
		if slices.Contains(strings.Split(string(content), "\n"), want) {
			return true, nil
		}
	}
	return false, nil
}
