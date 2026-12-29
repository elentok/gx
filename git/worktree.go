package git

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/elentok/gx/git/internal/run"
)

// Worktree represents a git worktree.
type Worktree struct {
	Path       string
	Name       string // path relative to the repo root
	Branch     string // short branch name, empty if detached
	Head       string // commit hash
	IsDetached bool
	IsBare     bool
	IsLocked   bool // by `git worktree lock`
	Prunable   bool // git sees no checkout behind the record; never set when locked
}

// ListWorktrees returns all linked worktrees for the repo (excludes the bare root).
func ListWorktrees(repo Repo) ([]Worktree, error) {
	out, _, err := run.Exec(repo.Root, []string{"worktree", "list", "--porcelain"})
	if err != nil {
		return nil, err
	}
	return parseWorktreePorcelain(out, repo.LinkedWorktreeDir()), nil
}

func parseWorktreePorcelain(out, worktreeDir string) []Worktree {
	var worktrees []Worktree
	var cur *Worktree

	flush := func() {
		if cur != nil && !cur.IsBare {
			worktrees = append(worktrees, *cur)
		}
		cur = nil
	}

	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			flush()
			continue
		}
		if after, ok := strings.CutPrefix(line, "worktree "); ok {
			flush()
			name := strings.TrimPrefix(after, worktreeDir+"/")
			cur = &Worktree{Path: after, Name: name}
		} else if cur == nil {
			continue
		} else if after, ok := strings.CutPrefix(line, "HEAD "); ok {
			cur.Head = after
		} else if after, ok := strings.CutPrefix(line, "branch "); ok {
			cur.Branch = strings.TrimPrefix(after, "refs/heads/")
		} else if line == "detached" {
			cur.IsDetached = true
		} else if line == "bare" {
			cur.IsBare = true
		} else if line == "locked" || strings.HasPrefix(line, "locked ") {
			cur.IsLocked = true
		} else if line == "prunable" || strings.HasPrefix(line, "prunable ") {
			cur.Prunable = true
		}
	}
	flush()

	return worktrees
}

// worktreeMu serializes worktree changes in this process: while git adds,
// removes or moves one, it reads the other entries under .git/worktrees and
// fails on one that a second call has only half written. It is a leaf lock.
var worktreeMu sync.Mutex

// changeWorktrees runs a `git worktree` subcommand that changes the worktree
// list. Every such call goes through here.
func changeWorktrees(dir string, args ...string) error {
	worktreeMu.Lock()
	defer worktreeMu.Unlock()
	_, _, err := run.Exec(dir, append([]string{"worktree"}, args...))
	return err
}

var (
	branchHeldRe     = regexp.MustCompile(`already (?:used by worktree|checked out) at '([^']+)'`)
	pathRegisteredRe = regexp.MustCompile(`'([^']+)' is a missing but already registered worktree`)
)

// addWorktreeHealing runs `git worktree add`. When git refuses because the
// branch or the target path is registered to a worktree whose folder is already
// gone, it prunes and retries once. A holder that still exists keeps git's
// original error.
func addWorktreeHealing(dir string, args ...string) error {
	err := changeWorktrees(dir, args...)
	var re *run.RunError
	if !errors.As(err, &re) {
		return err
	}
	m := branchHeldRe.FindStringSubmatch(re.Stderr)
	if m == nil {
		m = pathRegisteredRe.FindStringSubmatch(re.Stderr)
	}
	if m == nil {
		return err
	}
	if _, statErr := os.Stat(m[1]); !errors.Is(statErr, os.ErrNotExist) {
		return err
	}
	if pruneErr := changeWorktrees(dir, "prune"); pruneErr != nil {
		return err
	}
	// git creates the -b branch before it fails on the stale holder, so the
	// retry with -b would stop at "branch already exists". A pre-existing branch
	// fails earlier with that message, so -B here only re-points the branch git
	// just created, at the same ref.
	retry := slices.Clone(args)
	for i, a := range retry {
		if a == "-b" {
			retry[i] = "-B"
		}
	}
	return changeWorktrees(dir, retry...)
}

// RemoveWorktree removes a worktree by name or path.
func RemoveWorktree(repo Repo, name string, force bool) error {
	args := []string{"remove"}
	if force {
		args = append(args, "-f")
	}
	return changeWorktrees(repo.Root, append(args, name)...)
}

// MoveWorktree moves a worktree from one path to another.
func MoveWorktree(repo Repo, from, to string) error {
	return changeWorktrees(repo.Root, "move", from, to)
}

// AddWorktree creates a new linked worktree at newPath with a new branch newName,
// starting at fromRef (branch name, tag, or commit hash). fromRef may be empty,
// in which case git uses the current HEAD of the repo.
func AddWorktree(repo Repo, newName, newPath, fromRef string) error {
	if err := excludeWorktreeDir(repo); err != nil {
		return err
	}
	args := []string{"add", "-b", newName, newPath}
	if fromRef != "" {
		args = append(args, fromRef)
	}
	return markWorktreeExists(addWorktreeHealing(repo.Root, args...), newPath)
}

// WorktreeExistsError is a `git worktree add` that failed because the target
// folder already exists. A branch that is checked out elsewhere is a different
// failure and stays a plain git error.
type WorktreeExistsError struct{ err error }

func (e *WorktreeExistsError) Error() string { return e.err.Error() }
func (e *WorktreeExistsError) Unwrap() error { return e.err }

// markWorktreeExists keys on git's "'<path>' already exists" line, which names
// the folder; the branch variant ("a branch named 'x' already exists") does not.
func markWorktreeExists(err error, path string) error {
	var re *run.RunError
	if errors.As(err, &re) && strings.Contains(re.Stderr, "fatal: '"+path+"' already exists") {
		return &WorktreeExistsError{err: err}
	}
	return err
}

// AddDetachedWorktree creates a linked worktree at newPath with a detached HEAD
// at ref, so no branch is created and nothing is left behind to delete.
func AddDetachedWorktree(repo Repo, newPath, ref string) error {
	if err := excludeWorktreeDir(repo); err != nil {
		return err
	}
	return AddScratchWorktree(repo.Root, newPath, ref)
}

// AddScratchWorktree is AddDetachedWorktree for a checkout outside the repo: it
// leaves the repo's exclude file alone.
func AddScratchWorktree(dir, newPath, ref string) error {
	return changeWorktrees(dir, "add", "--detach", newPath, ref)
}

// AddWorktreeOnBranch creates a linked worktree at newPath attached to the
// existing local branch branch (no -b, no new branch created) — the
// resume-after-pause counterpart to AddWorktree's always-fresh-branch
// behavior, for reattaching to an iteration branch a prior pause left intact.
func AddWorktreeOnBranch(repo Repo, branch, newPath string) error {
	if err := excludeWorktreeDir(repo); err != nil {
		return err
	}
	return markWorktreeExists(addWorktreeHealing(repo.Root, "add", newPath, branch), newPath)
}

// worktreeExcludeEntry computes the .git/info/exclude entry for repo's
// linked-worktree directory. It returns ok == false for bare repos, where
// linked worktrees live outside Root and need no exclusion, and for repos
// whose WorktreeDir isn't under Root at all.
func worktreeExcludeEntry(repo Repo) (entry string, ok bool) {
	if repo.IsBare {
		return "", false
	}
	wtDir := repo.LinkedWorktreeDir()
	rel, err := filepath.Rel(repo.Root, wtDir)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return "", false
	}
	return filepath.ToSlash(rel) + "/", true
}

// isPathExcluded reports whether entry appears as an exact trimmed line in
// the exclude file at excludePath.
func isPathExcluded(excludePath, entry string) (bool, error) {
	data, err := os.ReadFile(excludePath)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.TrimSpace(line) == entry {
			return true, nil
		}
	}
	return false, nil
}

// excludeWorktreeDir makes sure the linked-worktree directory doesn't show up
// as untracked clutter in `git status` for the primary checkout, by appending
// an entry to .git/info/exclude (local-only, unlike .gitignore, so it isn't
// forced on the user via a committed file).
func excludeWorktreeDir(repo Repo) error {
	entry, ok := worktreeExcludeEntry(repo)
	if !ok {
		return nil
	}

	excludePath := filepath.Join(repo.Root, ".git", "info", "exclude")
	excluded, err := isPathExcluded(excludePath, entry)
	if err != nil {
		return err
	}
	if excluded {
		return nil
	}
	data, err := os.ReadFile(excludePath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(excludePath), 0755); err != nil {
		return err
	}
	f, err := os.OpenFile(excludePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	defer f.Close()

	prefix := ""
	if len(data) > 0 && !strings.HasSuffix(string(data), "\n") {
		prefix = "\n"
	}
	_, err = f.WriteString(prefix + entry + "\n")
	return err
}
