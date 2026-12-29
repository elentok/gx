package cleanupscan

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testutil"
)

// scanAgo is a commit or file time, in whole seconds as git stores it.
func scanAgo(d time.Duration) time.Time { return time.Now().Add(-d).Truncate(time.Second) }

func scanTouch(t *testing.T, path string, when time.Time) {
	t.Helper()
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
}

// scanStopped runs a git command that is meant to stop on a conflict.
func scanStopped(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := scanGitResult(dir, time.Now(), args...); err == nil {
		t.Fatalf("git %v succeeded, want a conflict:\n%s", args, out)
	}
}

func scanRepo(dir string) git.Repo { return git.Repo{Root: dir, Trunk: "main"} }

// scanByPath keys the rows that have a worktree of their own by its folder name.
func scanByPath(t *testing.T, repo git.Repo) map[string]WorktreeScan {
	t.Helper()
	scans, err := scanWorktrees(repo, nil)
	if err != nil {
		t.Fatalf("scanWorktrees: %v", err)
	}
	byPath := map[string]WorktreeScan{}
	for _, s := range scans {
		if s.Path != "" {
			byPath[filepath.Base(s.Path)] = s
		}
	}
	return byPath
}

func TestScanWorktrees_QuietSince(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	committed := scanAgo(30 * 24 * time.Hour)
	moved := scanAgo(20 * 24 * time.Hour)
	touched := scanAgo(10 * 24 * time.Hour)

	hash := scanCommitOnBranch(t, dir, "work", committed)
	for _, branch := range []string{"reflog", "loose", "packed"} {
		scanGit(t, dir, moved, "branch", branch, hash)
	}
	edited := filepath.Join(t.TempDir(), "edited")
	deleted := filepath.Join(t.TempDir(), "deleted")
	detached := filepath.Join(t.TempDir(), "detached")
	scanGit(t, dir, moved, "worktree", "add", "-b", "edited", edited, hash)
	scanGit(t, dir, moved, "worktree", "add", "-b", "deleted", deleted, hash)
	scanGit(t, dir, moved, "worktree", "add", "--detach", detached, hash)

	testutil.WriteFile(t, edited, "new/file.txt", "x")
	scanTouch(t, filepath.Join(edited, "new", "file.txt"), touched)
	if err := os.Remove(filepath.Join(deleted, "work.txt")); err != nil {
		t.Fatal(err)
	}
	scanTouch(t, deleted, touched)
	testutil.WriteFile(t, detached, "file.txt", "x")
	scanTouch(t, filepath.Join(detached, "file.txt"), touched)

	// packed: neither a reflog nor a loose ref.
	scanGit(t, dir, moved, "pack-refs", "--all")
	logs := filepath.Join(dir, ".git", "logs", "refs", "heads")
	for _, branch := range []string{"loose", "packed"} {
		if err := os.Remove(filepath.Join(logs, branch)); err != nil {
			t.Fatal(err)
		}
	}
	loose := filepath.Join(dir, ".git", "refs", "heads", "loose")
	testutil.WriteFile(t, dir, ".git/refs/heads/loose", hash+"\n")
	scanTouch(t, loose, touched)

	scans := scanByBranch(t, scanRepo(dir), nil)
	byPath := scanByPath(t, scanRepo(dir))

	for name, c := range map[string]struct {
		got  time.Time
		want time.Time
	}{
		"reflog entry":               {scans["reflog"].QuietSince, moved},
		"loose ref age":              {scans["loose"].QuietSince, touched},
		"commit date":                {scans["packed"].QuietSince, committed},
		"uncommitted file":           {scans["edited"].QuietSince, touched},
		"deleted file":               {scans["deleted"].QuietSince, touched},
		"detached, uncommitted file": {byPath["detached"].QuietSince, touched},
	} {
		if !c.got.Equal(c.want) {
			t.Errorf("%s: QuietSince = %v, want %v", name, c.got, c.want)
		}
	}
}

func TestScanWorktrees_ContainedFacts(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	old := scanAgo(10 * 24 * time.Hour)
	pushed := scanCommitOnBranch(t, dir, "pushed", old)
	scanCommitOnBranch(t, dir, "local-only", old)
	scanGit(t, dir, old, "update-ref", "refs/remotes/origin/pushed", pushed)

	wts := t.TempDir()
	for _, name := range []string{"on-local", "on-origin", "on-none"} {
		scanGit(t, dir, old, "worktree", "add", "--detach", filepath.Join(wts, name), "main")
	}
	scanGit(t, filepath.Join(wts, "on-local"), old, "checkout", "--detach", "local-only")
	for _, name := range []string{"on-origin", "on-none"} {
		scanGit(t, filepath.Join(wts, name), old, "commit", "--allow-empty", "-m", name)
	}
	scanGit(t, filepath.Join(wts, "on-origin"), old, "update-ref", "refs/remotes/origin/gone-locally", "HEAD")

	scans := scanByBranch(t, scanRepo(dir), nil)
	if !scans["pushed"].OnOrigin {
		t.Error("pushed: OnOrigin = false, want true")
	}
	if scans["local-only"].OnOrigin {
		t.Error("local-only: OnOrigin = true, want false")
	}
	byPath := scanByPath(t, scanRepo(dir))
	for name, want := range map[string]bool{"on-local": true, "on-origin": true, "on-none": false} {
		if got := byPath[name].HeadKept; got != want {
			t.Errorf("%s: HeadKept = %v, want %v", name, got, want)
		}
	}
}

func TestScanWorktrees_OperationInProgress(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	old := scanAgo(10 * 24 * time.Hour)
	for _, branch := range []string{"rebasing", "merging", "bisecting"} {
		scanCommitOnBranch(t, dir, branch, old)
	}
	for _, branch := range []string{"rebasing", "merging"} {
		// main gets another version of the branch's file, so both conflict.
		testutil.WriteFile(t, dir, branch+".txt", "main")
		testutil.CommitAll(t, dir, "conflict with "+branch)
	}
	for range 2 {
		scanGit(t, dir, old, "checkout", "bisecting")
		scanGit(t, dir, old, "commit", "--allow-empty", "-m", "more")
	}
	scanGit(t, dir, old, "checkout", "main")

	wts := t.TempDir()
	for _, branch := range []string{"rebasing", "merging", "bisecting"} {
		scanGit(t, dir, old, "worktree", "add", filepath.Join(wts, branch), branch)
	}
	scanStopped(t, filepath.Join(wts, "rebasing"), "rebase", "main")
	scanStopped(t, filepath.Join(wts, "merging"), "merge", "main")
	bisect := filepath.Join(wts, "bisecting")
	scanGit(t, bisect, old, "bisect", "start", "HEAD", "HEAD~3")

	byPath := scanByPath(t, scanRepo(dir))
	for name, want := range map[string]struct{ op, branch string }{
		"rebasing":  {"rebase", "rebasing"},
		"merging":   {"merge", ""},
		"bisecting": {"bisect", "bisecting"},
	} {
		got := byPath[name]
		if got.InProgress != want.op || got.InProgressBranch != want.branch {
			t.Errorf("%s worktree: InProgress/Branch = %q/%q, want %q/%q", name, got.InProgress, got.InProgressBranch, want.op, want.branch)
		}
	}

	scans := scanByBranch(t, scanRepo(dir), nil)
	_, store := testutil.RegisterProject(t, dir, "main")
	one, err := ScanWorktree(store, dir, "rebasing")
	if err != nil || one == nil {
		t.Fatalf("ScanWorktree = %v, %v", one, err)
	}
	for name, got := range map[string]WorktreeScan{"rebasing": scans["rebasing"], "bisecting": scans["bisecting"], "single": *one} {
		if got.InProgress == "" || filepath.Base(got.HeldBy) == "." {
			t.Errorf("%s branch = %+v, want the operation and the worktree holding it", name, got)
		}
	}
	if got := scans["merging"]; got.InProgress != "merge" {
		t.Errorf("merging branch InProgress = %q, want merge", got.InProgress)
	}
}

func TestScanWorktrees_RecordFacts(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	old := scanAgo(10 * 24 * time.Hour)
	wts := t.TempDir()
	for _, name := range []string{"locked", "gone", "empty", "files", "healthy"} {
		scanGit(t, dir, old, "worktree", "add", "-b", name, filepath.Join(wts, name), "main")
	}
	scanGit(t, dir, old, "worktree", "add", "--detach", filepath.Join(wts, "bad-head"), "main")
	testutil.WriteFile(t, dir, ".git/worktrees/bad-head/HEAD", "1111111111111111111111111111111111111111\n")
	scanGit(t, dir, old, "worktree", "lock", filepath.Join(wts, "locked"))
	for _, name := range []string{"gone", "empty"} {
		if err := os.RemoveAll(filepath.Join(wts, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(wts, "empty", "a", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(wts, "files", ".git")); err != nil {
		t.Fatal(err)
	}

	scans := scanByBranch(t, scanRepo(dir), nil)

	for name, want := range map[string]string{"gone": FolderGone, "empty": FolderEmpty, "files": FolderHasFiles, "healthy": "", "locked": ""} {
		if got := scans[name].Folder; got != want {
			t.Errorf("%s: Folder = %q, want %q", name, got, want)
		}
	}
	if !scans["locked"].Locked || scans["healthy"].Locked {
		t.Errorf("Locked = %v/%v, want true for locked only", scans["locked"].Locked, scans["healthy"].Locked)
	}
	if got := scanByPath(t, scanRepo(dir))["bad-head"].Problem; got != ProblemUnreadable {
		t.Errorf("bad-head: Problem = %q, want %q", got, ProblemUnreadable)
	}
}
