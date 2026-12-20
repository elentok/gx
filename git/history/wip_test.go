package history_test

import (
	"testing"

	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/testutil"
)

func wipTrailer(t *testing.T, dir string) map[string]string {
	t.Helper()
	m, err := history.TrailerMap(dir, "HEAD", "Ralph-Loop-Wip")
	if err != nil {
		t.Fatalf("TrailerMap: %v", err)
	}
	return m
}

func TestMakeWipCommit_DirtyWorktreeCommitsEditsWithTrailer(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	base := gitOut(t, dir, "rev-parse", "HEAD")
	testutil.WriteFile(t, dir, "a.txt", "a\n")

	if err := history.MakeWipCommit(dir); err != nil {
		t.Fatalf("MakeWipCommit: %v", err)
	}

	if got := gitOut(t, dir, "rev-parse", "HEAD~1"); got != base {
		t.Fatalf("parent = %s, want %s", got, base)
	}
	if got := gitOut(t, dir, "show", "--name-only", "--format=", "HEAD"); got != "a.txt" {
		t.Fatalf("commit files = %q", got)
	}
	if got := gitOut(t, dir, "status", "--porcelain"); got != "" {
		t.Fatalf("worktree not clean: %q", got)
	}
	if wipTrailer(t, dir)["1"] == "" {
		t.Fatal("tip lacks Ralph-Loop-Wip: 1")
	}
}

func TestMakeWipCommit_CleanWorktreeMakesEmptyCommit(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	base := gitOut(t, dir, "rev-parse", "HEAD")

	if err := history.MakeWipCommit(dir); err != nil {
		t.Fatalf("MakeWipCommit: %v", err)
	}

	if got := gitOut(t, dir, "rev-parse", "HEAD~1"); got != base {
		t.Fatalf("parent = %s, want %s", got, base)
	}
	if got := gitOut(t, dir, "show", "--name-only", "--format=", "HEAD"); got != "" {
		t.Fatalf("commit not empty: %q", got)
	}
	if wipTrailer(t, dir)["1"] == "" {
		t.Fatal("tip lacks Ralph-Loop-Wip: 1")
	}
}

func TestMakeWipCommit_ReusesCleanWipTipButNotDirtyOne(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	if err := history.MakeWipCommit(dir); err != nil {
		t.Fatalf("MakeWipCommit: %v", err)
	}
	tip := gitOut(t, dir, "rev-parse", "HEAD")

	if err := history.MakeWipCommit(dir); err != nil {
		t.Fatalf("MakeWipCommit again: %v", err)
	}
	if got := gitOut(t, dir, "rev-parse", "HEAD"); got != tip {
		t.Fatalf("clean WIP tip not reused: %s != %s", got, tip)
	}

	testutil.WriteFile(t, dir, "b.txt", "b\n")
	if err := history.MakeWipCommit(dir); err != nil {
		t.Fatalf("MakeWipCommit dirty: %v", err)
	}
	if got := gitOut(t, dir, "rev-parse", "HEAD~1"); got != tip {
		t.Fatalf("dirty run did not add a commit on %s, parent = %s", tip, got)
	}
}

func TestUndoWipCommit_RemovesWipTipKeepingEditsStaged(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	base := gitOut(t, dir, "rev-parse", "HEAD")
	testutil.WriteFile(t, dir, "a.txt", "a\n")
	if err := history.MakeWipCommit(dir); err != nil {
		t.Fatalf("MakeWipCommit: %v", err)
	}

	removed, err := history.UndoWipCommit(dir)
	if err != nil {
		t.Fatalf("UndoWipCommit: %v", err)
	}
	if !removed {
		t.Fatal("removed = false, want true")
	}
	if got := gitOut(t, dir, "rev-parse", "HEAD"); got != base {
		t.Fatalf("tip = %s, want %s", got, base)
	}
	if got := gitOut(t, dir, "diff", "--cached", "--name-only"); got != "a.txt" {
		t.Fatalf("staged = %q, want a.txt", got)
	}
}

func TestUndoWipCommit_LeavesRealCommitAlone(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	testutil.WriteFile(t, dir, "a.txt", "a\n")
	testutil.CommitAll(t, dir, "real")
	tip := gitOut(t, dir, "rev-parse", "HEAD")

	removed, err := history.UndoWipCommit(dir)
	if err != nil {
		t.Fatalf("UndoWipCommit: %v", err)
	}
	if removed {
		t.Fatal("removed = true, want false")
	}
	if got := gitOut(t, dir, "rev-parse", "HEAD"); got != tip {
		t.Fatalf("tip moved to %s", got)
	}
}
