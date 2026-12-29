package git_test

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testutil"
)

// A post-checkout hook holds one add open, so the other changes overlap it for
// certain instead of by luck.
func TestWorktreeChangesSerialize(t *testing.T) {
	t.Parallel()
	repoDir := testutil.TempRepo(t)
	repo, err := git.FindRepo(repoDir)
	if err != nil {
		t.Fatalf("FindRepo: %v", err)
	}
	outside := evalDir(t, t.TempDir())
	path := func(name string) string { return filepath.Join(outside, name) }
	for _, name := range []string{"to-remove", "to-move"} {
		if err := git.AddWorktree(*repo, name, path(name), ""); err != nil {
			t.Fatalf("AddWorktree %s: %v", name, err)
		}
	}

	marker, release := path("marker"), path("release")
	hooks := path("hooks")
	if err := os.Mkdir(hooks, 0o755); err != nil {
		t.Fatal(err)
	}
	// The loop also ends when the temp dir is gone, so no hook outlives the test.
	hook := fmt.Sprintf(`#!/bin/sh
case "$PWD" in
*/held)
	: >'%[1]s'
	while [ -d '%[3]s' ] && [ ! -f '%[2]s' ]; do sleep 0.01; done
	;;
esac
`, marker, release, outside)
	if err := os.WriteFile(filepath.Join(hooks, "post-checkout"), []byte(hook), 0o755); err != nil {
		t.Fatal(err)
	}
	// Set in the repo, so a hooks path in the machine's git config cannot win.
	testutil.MustGitExported(t, repoDir, "config", "core.hooksPath", hooks)

	var wg sync.WaitGroup
	start := func(op func() error) <-chan error {
		done := make(chan error, 1)
		wg.Go(func() { done <- op() })
		return done
	}
	releaseHook := func() { testutil.WriteFile(t, outside, "release", "") }
	t.Cleanup(func() {
		releaseHook()
		wg.Wait()
	})

	held := start(func() error { return git.AddWorktree(*repo, "held", path("held"), "") })
	deadline := time.After(10 * time.Second)
	for {
		if _, err := os.Stat(marker); err == nil {
			break
		}
		select {
		case err := <-held:
			t.Fatalf("first add ended before its hook held it: %v", err)
		case <-deadline:
			t.Fatal("the post-checkout hook never ran")
		case <-time.After(5 * time.Millisecond):
		}
	}

	second := start(func() error { return git.AddWorktree(*repo, "second", path("second"), "") })
	removed := start(func() error { return git.RemoveWorktree(*repo, path("to-remove"), false) })
	moved := start(func() error { return git.MoveWorktree(*repo, path("to-move"), path("moved")) })
	select {
	case err := <-second:
		t.Fatalf("second add finished while the first was held: %v", err)
	case err := <-removed:
		t.Fatalf("remove finished while the first add was held: %v", err)
	case err := <-moved:
		t.Fatalf("move finished while the first add was held: %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	releaseHook()
	for name, done := range map[string]<-chan error{"first add": held, "second add": second, "remove": removed, "move": moved} {
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s did not finish after the release", name)
		}
	}
}

func TestListWorktrees_empty(t *testing.T) {
	t.Parallel()
	repoDir := tempBareRepoLight(t)
	repo, _ := git.FindRepo(repoDir)

	wts, err := git.ListWorktrees(*repo)
	if err != nil {
		t.Fatalf("ListWorktrees: %v", err)
	}
	// Bare repo with no linked worktrees should return empty
	if len(wts) != 0 {
		t.Errorf("got %d worktrees, want 0", len(wts))
	}
}

func TestListWorktrees_withWorktrees(t *testing.T) {
	t.Parallel()
	repoDir := tempBareRepoWithWorktreesLight(t, "feature-a", "feature-b")
	repo, _ := git.FindRepo(repoDir)

	wts, err := git.ListWorktrees(*repo)
	if err != nil {
		t.Fatalf("ListWorktrees: %v", err)
	}
	if len(wts) != 2 {
		t.Fatalf("got %d worktrees, want 2", len(wts))
	}

	names := map[string]bool{}
	for _, wt := range wts {
		names[wt.Name] = true
		if wt.Branch == "" {
			t.Errorf("worktree %q has empty Branch", wt.Name)
		}
		if wt.Head == "" {
			t.Errorf("worktree %q has empty Head", wt.Name)
		}
	}
	if !names["feature-a"] {
		t.Error("missing worktree feature-a")
	}
	if !names["feature-b"] {
		t.Error("missing worktree feature-b")
	}
}

func TestListWorktrees_paths(t *testing.T) {
	t.Parallel()
	repoDir := tempBareRepoWithWorktreesLight(t, "my-feature")
	repo, _ := git.FindRepo(repoDir)

	wts, err := git.ListWorktrees(*repo)
	if err != nil {
		t.Fatalf("ListWorktrees: %v", err)
	}
	if len(wts) != 1 {
		t.Fatalf("got %d worktrees, want 1", len(wts))
	}

	wt := wts[0]
	if wt.Name != "my-feature" {
		t.Errorf("Name = %q, want %q", wt.Name, "my-feature")
	}
	if wt.Path != filepath.Join(repoDir, "my-feature") {
		t.Errorf("Path = %q, want %q", wt.Path, filepath.Join(repoDir, "my-feature"))
	}
	if wt.Branch != "my-feature" {
		t.Errorf("Branch = %q, want %q", wt.Branch, "my-feature")
	}
}

func TestAddWorktree(t *testing.T) {
	t.Parallel()
	repoDir := tempBareRepoLight(t)
	repo, _ := git.FindRepo(repoDir)

	newPath := filepath.Join(repoDir, "feature")
	if err := git.AddWorktree(*repo, "feature", newPath, "main"); err != nil {
		t.Fatalf("AddWorktree: %v", err)
	}

	wts, err := git.ListWorktrees(*repo)
	if err != nil {
		t.Fatalf("ListWorktrees: %v", err)
	}
	if len(wts) != 1 {
		t.Fatalf("got %d worktrees after add, want 1", len(wts))
	}
	if wts[0].Name != "feature" {
		t.Errorf("Name = %q, want %q", wts[0].Name, "feature")
	}
	if wts[0].Branch != "feature" {
		t.Errorf("Branch = %q, want %q", wts[0].Branch, "feature")
	}
}

func TestAddWorktree_existingFolderIsTyped(t *testing.T) {
	t.Parallel()
	repoDir := tempBareRepoLight(t)
	repo, _ := git.FindRepo(repoDir)
	taken := filepath.Join(repoDir, "taken")
	if err := os.MkdirAll(filepath.Join(taken, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(taken, "sub", "f"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := git.AddWorktree(*repo, "taken", taken, "main")
	var exists *git.WorktreeExistsError
	if !errors.As(err, &exists) {
		t.Fatalf("AddWorktree on existing folder = %v, want *WorktreeExistsError", err)
	}
	if !strings.Contains(err.Error(), "already exists") {
		t.Errorf("reason text lost: %v", err)
	}

	// A branch that already exists is a different failure.
	other := filepath.Join(repoDir, "other")
	err = git.AddWorktree(*repo, "main", other, "main")
	var again *git.WorktreeExistsError
	if err == nil || errors.As(err, &again) {
		t.Errorf("duplicate branch = %v, want a plain git error", err)
	}
}

func TestAddWorktreeOnBranch(t *testing.T) {
	t.Parallel()
	repoDir := tempBareRepoLight(t)
	repo, _ := git.FindRepo(repoDir)

	// Simulate a pause: a branch created by an earlier AddWorktree survives
	// after its worktree is removed.
	firstPath := filepath.Join(repoDir, "feature")
	if err := git.AddWorktree(*repo, "feature", firstPath, "main"); err != nil {
		t.Fatalf("AddWorktree: %v", err)
	}
	if err := git.RemoveWorktree(*repo, firstPath, false); err != nil {
		t.Fatalf("RemoveWorktree: %v", err)
	}

	resumedPath := filepath.Join(repoDir, "feature-resumed")
	if err := git.AddWorktreeOnBranch(*repo, "feature", resumedPath); err != nil {
		t.Fatalf("AddWorktreeOnBranch: %v", err)
	}

	wts, err := git.ListWorktrees(*repo)
	if err != nil {
		t.Fatalf("ListWorktrees: %v", err)
	}
	if len(wts) != 1 {
		t.Fatalf("got %d worktrees after AddWorktreeOnBranch, want 1", len(wts))
	}
	if wts[0].Branch != "feature" {
		t.Errorf("Branch = %q, want %q", wts[0].Branch, "feature")
	}
	if wts[0].Path != resumedPath {
		t.Errorf("Path = %q, want %q", wts[0].Path, resumedPath)
	}
}

func TestAddWorktreeOnBranch_StaleRegistrationIsPrunedAndRetried(t *testing.T) {
	t.Parallel()
	repoDir := tempBareRepoLight(t)
	repo, _ := git.FindRepo(repoDir)
	firstPath := filepath.Join(repoDir, "feature")
	if err := git.AddWorktree(*repo, "feature", firstPath, "main"); err != nil {
		t.Fatalf("AddWorktree: %v", err)
	}
	if err := os.RemoveAll(firstPath); err != nil {
		t.Fatal(err)
	}

	newPath := filepath.Join(repoDir, "feature-again")
	if err := git.AddWorktreeOnBranch(*repo, "feature", newPath); err != nil {
		t.Fatalf("AddWorktreeOnBranch: %v", err)
	}
	wts, err := git.ListWorktrees(*repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(wts) != 1 || wts[0].Path != newPath || wts[0].Branch != "feature" {
		t.Errorf("worktrees = %+v, want only %s on feature", wts, newPath)
	}
}

func TestAddWorktree_DeletedFolderAtTheSamePathIsPrunedAndRetried(t *testing.T) {
	t.Parallel()
	for name, add := range map[string]func(git.Repo, string) error{
		"on the branch": func(repo git.Repo, path string) error {
			return git.AddWorktreeOnBranch(repo, "feature", path)
		},
		"new branch": func(repo git.Repo, path string) error {
			if err := git.DeleteRef(repo.Root, "refs/heads/feature"); err != nil {
				return err
			}
			return git.AddWorktree(repo, "feature", path, "main")
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repoDir := tempBareRepoLight(t)
			repo, _ := git.FindRepo(repoDir)
			path := filepath.Join(repoDir, "feature")
			if err := git.AddWorktree(*repo, "feature", path, "main"); err != nil {
				t.Fatalf("AddWorktree: %v", err)
			}
			if err := os.RemoveAll(path); err != nil {
				t.Fatal(err)
			}

			err := add(*repo, path)

			if err != nil {
				t.Fatalf("add at the deleted path: %v", err)
			}
			wts, err := git.ListWorktrees(*repo)
			if err != nil {
				t.Fatal(err)
			}
			if len(wts) != 1 || wts[0].Path != path || wts[0].Branch != "feature" {
				t.Errorf("worktrees = %+v, want only %s on feature", wts, path)
			}
		})
	}
}

func TestAddWorktreeOnBranch_LiveWorktreeKeepsTheError(t *testing.T) {
	t.Parallel()
	repoDir := tempBareRepoLight(t)
	repo, _ := git.FindRepo(repoDir)
	livePath := filepath.Join(repoDir, "feature")
	if err := git.AddWorktree(*repo, "feature", livePath, "main"); err != nil {
		t.Fatalf("AddWorktree: %v", err)
	}

	err := git.AddWorktreeOnBranch(*repo, "feature", filepath.Join(repoDir, "second"))
	if err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("err = %v, want the already-used-by-worktree error", err)
	}
	wts, lerr := git.ListWorktrees(*repo)
	if lerr != nil {
		t.Fatal(lerr)
	}
	if len(wts) != 1 || wts[0].Path != livePath {
		t.Errorf("worktrees = %+v, want the live one kept", wts)
	}
}

func TestAddWorktree_StaleRegistrationIsPrunedAndRetried(t *testing.T) {
	t.Parallel()
	repoDir := tempBareRepoLight(t)
	repo, _ := git.FindRepo(repoDir)
	firstPath := filepath.Join(repoDir, "feature")
	if err := git.AddWorktree(*repo, "feature", firstPath, "main"); err != nil {
		t.Fatalf("AddWorktree: %v", err)
	}
	if err := os.RemoveAll(firstPath); err != nil {
		t.Fatal(err)
	}
	// Delete the branch ref directly: git branch -D refuses a registered one.
	if err := git.DeleteRef(repoDir, "refs/heads/feature"); err != nil {
		t.Fatalf("DeleteRef: %v", err)
	}

	newPath := filepath.Join(repoDir, "feature-again")
	if err := git.AddWorktree(*repo, "feature", newPath, "main"); err != nil {
		t.Fatalf("AddWorktree: %v", err)
	}
	wts, err := git.ListWorktrees(*repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(wts) != 1 || wts[0].Path != newPath {
		t.Errorf("worktrees = %+v, want only %s", wts, newPath)
	}
}

func TestAddWorktree_standardRepo_underDotWorktrees(t *testing.T) {
	t.Parallel()
	repoDir := testutil.TempRepo(t)
	repo, err := git.FindRepo(repoDir)
	if err != nil {
		t.Fatalf("FindRepo: %v", err)
	}

	newPath := filepath.Join(repo.LinkedWorktreeDir(), "feature")
	if err := git.AddWorktree(*repo, "feature", newPath, "main"); err != nil {
		t.Fatalf("AddWorktree: %v", err)
	}

	wantPath := filepath.Join(repoDir, ".worktrees", "feature")
	if newPath != wantPath {
		t.Fatalf("newPath = %q, want %q", newPath, wantPath)
	}
	if _, err := os.Stat(newPath); err != nil {
		t.Errorf("worktree not created at %q: %v", newPath, err)
	}

	excludePath := filepath.Join(repoDir, ".git", "info", "exclude")
	data, err := os.ReadFile(excludePath)
	if err != nil {
		t.Fatalf("reading %s: %v", excludePath, err)
	}
	found := false
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.TrimSpace(line) == ".worktrees/" {
			found = true
		}
	}
	if !found {
		t.Errorf("%s does not contain %q, got: %q", excludePath, ".worktrees/", string(data))
	}

	cmd := exec.Command("git", "status", "--porcelain")
	cmd.Dir = repoDir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git status: %v", err)
	}
	if strings.Contains(string(out), ".worktrees") {
		t.Errorf("git status shows .worktrees as untracked: %q", string(out))
	}
}

func TestRemoveWorktree(t *testing.T) {
	t.Parallel()
	repoDir := tempBareRepoWithWorktreesLight(t, "to-delete", "keep")
	repo, _ := git.FindRepo(repoDir)

	if err := git.RemoveWorktree(*repo, "to-delete", false); err != nil {
		t.Fatalf("RemoveWorktree: %v", err)
	}

	wts, _ := git.ListWorktrees(*repo)
	for _, wt := range wts {
		if wt.Name == "to-delete" {
			t.Error("worktree to-delete still exists after removal")
		}
	}
}

func TestListWorktrees_prunable(t *testing.T) {
	t.Parallel()
	repoDir := tempBareRepoWithWorktreesLight(t, "gone", "healthy")
	repo, _ := git.FindRepo(repoDir)
	if err := os.RemoveAll(filepath.Join(repoDir, "gone")); err != nil {
		t.Fatal(err)
	}

	wts, err := git.ListWorktrees(*repo)
	if err != nil {
		t.Fatalf("ListWorktrees: %v", err)
	}
	got := map[string]bool{}
	for _, wt := range wts {
		got[wt.Branch] = wt.Prunable
	}
	if want := map[string]bool{"gone": true, "healthy": false}; !maps.Equal(got, want) {
		t.Errorf("prunable by branch = %v, want %v", got, want)
	}
}

func TestMoveWorktree(t *testing.T) {
	t.Parallel()
	repoDir := tempBareRepoWithWorktreesLight(t, "my-branch")
	repo, _ := git.FindRepo(repoDir)

	oldPath := filepath.Join(repoDir, "my-branch")
	newPath := filepath.Join(repoDir, "my-branch-moved")

	if err := git.MoveWorktree(*repo, oldPath, newPath); err != nil {
		t.Fatalf("MoveWorktree: %v", err)
	}

	wts, err := git.ListWorktrees(*repo)
	if err != nil {
		t.Fatalf("ListWorktrees: %v", err)
	}
	found := false
	for _, wt := range wts {
		if wt.Path == oldPath {
			t.Error("old path still exists in worktrees after move")
		}
		if wt.Path == newPath {
			found = true
		}
	}
	if !found {
		t.Error("new path not found in worktrees after move")
	}
}
