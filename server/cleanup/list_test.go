package cleanup_test

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

// oldBranch leaves a branch with one commit of its own, dated long ago, and
// returns to main.
func oldBranch(t *testing.T, repo, branch string) {
	t.Helper()
	gitIn(t, repo, "switch", "-c", branch, "main")
	name := filepath.Base(branch) + ".txt"
	if err := os.WriteFile(filepath.Join(repo, name), []byte(branch), 0o644); err != nil {
		t.Fatal(err)
	}
	testutil.CommitAll(t, repo, branch)
	testutil.AmendAged(t, repo)
	gitIn(t, repo, "switch", "main")
}

// scannedList is the all-projects read once every project has a stored scan.
func scannedList(t *testing.T, h *servertest.Harness) ops.CleanupList {
	t.Helper()
	ctx := context.Background()
	list, err := h.Client.Reads.CleanupAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range list.Projects {
		// The report waits for the scan. The list below carries a failed one.
		_, _ = h.Client.Reads.Cleanup(ctx, p.Project)
	}
	if list, err = h.Client.Reads.CleanupAll(ctx); err != nil {
		t.Fatal(err)
	}
	return list
}

// cleanupRows is the all-projects read's rows.
func cleanupRows(t *testing.T, h *servertest.Harness) map[string]string {
	t.Helper()
	return rowReasons(scannedList(t, h).Rows)
}

// mergedWorktree gives repo a long-merged branch checked out in a worktree.
func mergedWorktree(t *testing.T, repo, branch string) string {
	t.Helper()
	oldBranch(t, repo, branch)
	gitIn(t, repo, "merge", "--ff-only", branch)
	wt := filepath.Join(t.TempDir(), "wt")
	gitIn(t, repo, "worktree", "add", wt, branch)
	return wt
}

func TestCleanupList_ALiveChatHidesTheWorktreeItWasStartedIn(t *testing.T) {
	repo := listRepo(t)
	wt := mergedWorktree(t, repo, "done")
	if err := testutil.AgeRepo(repo); err != nil {
		t.Fatal(err)
	}
	h := startCleanupWithChats(t, repo)
	want := map[string]string{"proj:worktree:done": "safe: Merged into main"}
	if got := cleanupRows(t, h); !maps.Equal(got, want) {
		t.Fatalf("rows before the chat = %v, want %v", got, want)
	}

	startChat(t, h, wt)

	if got := cleanupRows(t, h); len(got) != 0 {
		t.Errorf("rows = %v, want none", got)
	}
	rep, err := h.Client.Reads.Cleanup(context.Background(), "proj")
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Rows) != 0 {
		t.Errorf("report rows = %+v, want none", rep.Rows)
	}
}

func TestCleanupList_LeftoversOfAnArchivedEpicAreRows(t *testing.T) {
	repo := listRepo(t)
	oldBranch(t, repo, "ralph-loop/gone-item-01")
	gitIn(t, repo, "merge", "--ff-only", "ralph-loop/gone-item-01")
	mergedWorktree(t, repo, "ralph-loop/gone-item-02")
	if err := testutil.AgeRepo(repo); err != nil {
		t.Fatal(err)
	}
	store := t.TempDir()
	if err := servertest.WriteEpic(store, "proj", ".archive/gone"); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepo(t, store, "proj", repo)

	got := cleanupRows(t, servertest.StartWithStore(t, store))

	want := map[string]string{
		"proj:branch:ralph-loop/gone-item-01":   "safe: Merged into main",
		"proj:worktree:ralph-loop/gone-item-02": "safe: Merged into main",
	}
	if !maps.Equal(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
}

// listRepo makes a repo whose trunk is main.
func listRepo(t *testing.T) string {
	t.Helper()
	repo := testutil.TempRepo(t)
	gitIn(t, repo, "branch", "-M", "main")
	return repo
}

func rowReasons(rows []ops.CleanupRow) map[string]string {
	got := map[string]string{}
	for _, r := range rows {
		got[r.ID] = r.Verdict + ": " + r.Reason
	}
	return got
}

func TestCleanupList_RowsOfEveryProject(t *testing.T) {
	demo, second := listRepo(t), listRepo(t)

	for _, b := range []string{"checked-out", "quiet", "locked", "dirty", "recent"} {
		oldBranch(t, demo, b)
	}
	locked, dirty := filepath.Join(t.TempDir(), "locked"), filepath.Join(t.TempDir(), "dirty")
	gitIn(t, demo, "worktree", "add", locked, "locked")
	gitIn(t, demo, "worktree", "lock", locked)
	gitIn(t, demo, "worktree", "add", dirty, "dirty")
	scratch := filepath.Join(dirty, "scratch.txt")
	if err := os.WriteFile(scratch, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, demo, "switch", "checked-out")
	if err := testutil.AgeRepo(demo, scratch); err != nil {
		t.Fatal(err)
	}
	// Moved after the aging, so its ref is new.
	gitIn(t, demo, "branch", "-f", "recent", "quiet")

	oldBranch(t, second, "other")
	if err := testutil.AgeRepo(second); err != nil {
		t.Fatal(err)
	}

	store := t.TempDir()
	for _, p := range []string{"demo", "second", "notes", "broken"} {
		if err := servertest.WriteEpic(store, p, ""); err != nil {
			t.Fatal(err)
		}
	}
	servertest.SetProjectRepo(t, store, "demo", demo)
	servertest.SetProjectRepo(t, store, "second", second)
	servertest.SetProjectRepo(t, store, "broken", t.TempDir())
	h := servertest.StartWithStore(t, store)
	ctx := context.Background()

	list := scannedList(t, h)
	// The trunk, the main checkout's branch, the locked worktree and the
	// recently moved branch have no row.
	wantDemo := map[string]string{
		"demo:branch:quiet":   "unclear: 1 commit only on this Mac",
		"demo:worktree:dirty": "unclear: Uncommitted changes in 1 file",
	}
	want := maps.Clone(wantDemo)
	want["second:branch:other"] = "unclear: 1 commit only on this Mac"
	if got := rowReasons(list.Rows); !maps.Equal(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
	var names, failed []string
	for _, p := range list.Projects {
		names = append(names, p.Project)
		if p.Error != "" {
			failed = append(failed, p.Project)
		}
	}
	slices.Sort(names)
	// The Server makes scratch, a project with no VCS.
	if !slices.Equal(names, []string{"broken", "demo", "notes", "scratch", "second"}) || !slices.Equal(failed, []string{"broken"}) {
		t.Errorf("projects = %+v, want every project with an error on broken only", list.Projects)
	}

	rep, err := h.Client.Reads.Cleanup(ctx, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if got := rowReasons(rep.Rows); !maps.Equal(got, wantDemo) {
		t.Errorf("demo rows = %v, want %v", got, wantDemo)
	}
	// The report's own fields still list what the rows leave out.
	// git reports the path with its symlinks resolved.
	real, err := filepath.EvalSymlinks(locked)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Project != "demo" || findWorktree(rep, real) == nil {
		t.Errorf("report = %+v, want project demo with the locked worktree", rep)
	}
}
