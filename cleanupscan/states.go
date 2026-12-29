package cleanupscan

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
)

// The values of WorktreeScan.Problem.
const (
	ProblemBroken     = "broken record"
	ProblemUnreadable = "cannot be read"
)

// The values of WorktreeScan.Folder.
const (
	FolderGone     = "gone"
	FolderEmpty    = "empty"
	FolderHasFiles = "holds files"
)

// maxGitCalls bounds the `git status` calls of the whole process, and the calls
// of one inParallel.
const maxGitCalls = 8

// statusSlots is shared by all scans, because every project is scanned at once.
var statusSlots = make(chan struct{}, maxGitCalls)

func uncommittedPaths(dir string) ([]string, error) {
	statusSlots <- struct{}{}
	defer func() { <-statusSlots }()
	return git.UncommittedPaths(dir)
}

// inParallel calls f for 0..n-1, maxGitCalls at a time, and waits for all.
func inParallel(n int, f func(i int)) {
	slots := make(chan struct{}, maxGitCalls)
	var wg sync.WaitGroup
	for i := range n {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			f(i)
		})
	}
	wg.Wait()
}

// worktreeState is what a scan knows about one worktree's files. The zero
// value is a clean worktree, and also a branch with no worktree.
type worktreeState struct {
	dirty         bool
	problem       string
	folder        string
	locked        bool
	main          bool
	dirtyFiles    int
	problemDetail string
	// changedAt is the newest change to an uncommitted file.
	changedAt        time.Time
	inProgress       string
	inProgressBranch string
	// filesToken covers the uncommitted files, or every file of a folder with a
	// problem.
	filesToken string
}

// readWorktreeStates asks each worktree once, keyed by its path.
func readWorktreeStates(worktrees []git.Worktree) map[string]worktreeState {
	states := make([]worktreeState, len(worktrees))
	inParallel(len(worktrees), func(i int) { states[i] = readWorktreeState(worktrees[i]) })

	byPath := map[string]worktreeState{}
	for i, wt := range worktrees {
		byPath[wt.Path] = states[i]
	}
	return byPath
}

func readWorktreeState(wt git.Worktree) worktreeState {
	state := readGitState(wt)
	if state.problem != "" {
		state.filesToken = filesToken(wt.Path, allFiles(wt.Path))
	}
	return state
}

func readGitState(wt git.Worktree) worktreeState {
	state := worktreeState{locked: wt.IsLocked}
	// git does not mark a locked worktree as prunable, and `git status` in a
	// folder with no .git answers for the repo around it.
	if _, err := os.Lstat(filepath.Join(wt.Path, ".git")); wt.Prunable || err != nil {
		state.problem, state.folder = ProblemBroken, brokenFolder(wt.Path)
		return state
	}
	gitDir, commonDir, err := git.GitDirs(wt.Path)
	if err != nil {
		return state.unreadable(err)
	}
	// Only a linked worktree has a git dir apart from the repo's.
	state.main = filepath.Clean(gitDir) == commonDir
	state.inProgress, state.inProgressBranch = history.OperationInProgress(gitDir)
	paths, err := uncommittedPaths(wt.Path)
	if err != nil {
		return state.unreadable(err)
	}
	state.dirty = len(paths) > 0
	if state.dirty {
		state.dirtyFiles = len(paths)
		state.changedAt = newestChange(wt.Path, paths)
		state.filesToken = filesToken(wt.Path, paths)
	}
	return state
}

func (s worktreeState) unreadable(err error) worktreeState {
	s.problem, s.problemDetail = ProblemUnreadable, err.Error()
	return s
}

// newestChange is the newest modification time of paths under root. A deleted
// file has no time, so its nearest existing parent folder stands in.
func newestChange(root string, paths []string) time.Time {
	var newest time.Time
	for _, p := range paths {
		for path := filepath.Join(root, p); ; path = filepath.Dir(path) {
			info, err := os.Lstat(path)
			if err == nil {
				newest = latest(newest, info.ModTime())
			}
			if err == nil || path == root || path == filepath.Dir(path) {
				break
			}
		}
	}
	return newest
}

// brokenFolder says what is left of a broken record's folder. One that cannot
// be read counts as holding files, so nothing takes it for safe to remove.
func brokenFolder(path string) string {
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return FolderGone
	}
	found := FolderEmpty
	err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		// A path that is itself a file is content too.
		if err != nil || !d.IsDir() {
			found = FolderHasFiles
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		return FolderHasFiles
	}
	return found
}

func latest(times ...time.Time) time.Time {
	var newest time.Time
	for _, t := range times {
		if t.After(newest) {
			newest = t
		}
	}
	return newest
}
