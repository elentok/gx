package cleanup_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

func TestCleanupRead_SizesLandInTheBackgroundAndPublishAnEvent(t *testing.T) {
	store := t.TempDir()
	repo, wt := testutil.TempRepoWithLinkedWorktree(t, "feature-x")
	if err := servertest.WriteEpic(store, "proj", ""); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs, err := h.Client.Events(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}

	first, err := h.Client.Reads.Cleanup(ctx, "proj")
	if err != nil {
		t.Fatal(err)
	}
	got := findWorktree(first, wt)
	if got == nil {
		t.Fatalf("worktree %s missing from %+v", wt, first.Worktrees)
	}
	if got.SizeBytes != nil {
		t.Errorf("first read already has a size: %d", *got.SizeBytes)
	}

	for ev := range evs {
		if ev.Type == ops.EventCleanupSizeChanged && ev.Address == "proj" {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("no cleanup-size-changed event")
		}
	}
	second, err := h.Client.Reads.Cleanup(ctx, "proj")
	if err != nil {
		t.Fatal(err)
	}
	got = findWorktree(second, wt)
	if got == nil || got.SizeBytes == nil || *got.SizeBytes == 0 {
		t.Errorf("size after the event = %+v", got)
	}
}

func TestCleanupRead_UnknownProjectIs404(t *testing.T) {
	h := servertest.StartWithStore(t, t.TempDir())
	_, err := h.Client.Reads.Cleanup(context.Background(), "nope")
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("err = %v, want a 404", err)
	}
}

func actionsByBranch(t *testing.T, h *servertest.Harness) map[string]string {
	t.Helper()
	rep, err := h.Client.Reads.Cleanup(context.Background(), "proj")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, wt := range rep.Worktrees {
		got[wt.Branch] = wt.Action
	}
	return got
}

func TestCleanupRead_FreshSquashMergedBranchGetsTheMergedDelete(t *testing.T) {
	repo := testutil.TempRepo(t)
	trunk := strings.TrimSpace(gitIn(t, repo, "branch", "--show-current"))
	gitIn(t, repo, "switch", "-c", "squashed")
	commitFile(t, repo, "s.txt")
	gitIn(t, repo, "switch", trunk)
	gitIn(t, repo, "merge", "--squash", "squashed")
	testutil.CommitAll(t, repo, "squash")
	h := startCleanup(t, repo)

	if got := actionsByBranch(t, h)["squashed"]; got != ops.CleanupActionMergedDelete {
		t.Errorf("action = %q, want %q", got, ops.CleanupActionMergedDelete)
	}
}

func TestCleanupRead_RecentCommitUnmergedCleanWorktreeGetsTheUnmergedRemove(t *testing.T) {
	repo, wt := testutil.TempRepoWithLinkedWorktree(t, "feature-x")
	commitFile(t, wt, "x.txt")
	h := startCleanup(t, repo)

	if got := actionsByBranch(t, h)["feature-x"]; got != ops.CleanupActionUnmergedRemove {
		t.Errorf("action = %q, want %q", got, ops.CleanupActionUnmergedRemove)
	}
}

func TestCleanupRead_DetachedWorktreeGetsNoAction(t *testing.T) {
	repo := testutil.TempRepo(t)
	detached := filepath.Join(repo, ".worktrees", "detached")
	gitIn(t, repo, "worktree", "add", "--detach", detached)
	h := startCleanup(t, repo)

	rep, err := h.Client.Reads.Cleanup(context.Background(), "proj")
	if err != nil {
		t.Fatal(err)
	}
	wt := findWorktree(rep, detached)
	if wt == nil || wt.Action != "" {
		t.Errorf("detached row = %+v, want no action", wt)
	}
}

func TestCleanup_BadWorktreeRowHasAProblemAndRefusesEveryWrite(t *testing.T) {
	cases := []struct {
		name    string
		problem string
		breakIt func(t *testing.T, repo, wt string)
	}{
		{"folder deleted", cleanupscan.ProblemBroken, func(t *testing.T, repo, wt string) {
			removeAll(t, wt)
		}},
		{"locked worktree without .git", cleanupscan.ProblemBroken, func(t *testing.T, repo, wt string) {
			gitIn(t, repo, "worktree", "lock", wt)
			removeAll(t, filepath.Join(wt, ".git"))
		}},
		{"status fails", cleanupscan.ProblemUnreadable, func(t *testing.T, repo, wt string) {
			index := filepath.Join(strings.TrimSpace(gitIn(t, wt, "rev-parse", "--absolute-git-dir")), "index")
			if err := os.WriteFile(index, []byte("junk"), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// "bad" sits on trunk, so a healthy row of it would be removable.
			repo, wt := testutil.TempRepoWithLinkedWorktree(t, "bad")
			healthy := filepath.Join(repo, ".worktrees", "healthy")
			gitIn(t, repo, "worktree", "add", "-b", "healthy", healthy)
			tc.breakIt(t, repo, wt)
			h := startCleanup(t, repo)
			ctx := context.Background()

			rep, err := h.Client.Reads.Cleanup(ctx, "proj")
			if err != nil {
				t.Fatal(err)
			}
			bad, good := findWorktree(rep, wt), findWorktree(rep, healthy)
			if bad == nil || bad.Problem != tc.problem || bad.Action != "" || bad.Recommendation != "" {
				t.Errorf("bad row = %+v, want problem %q, no action, no recommendation", bad, tc.problem)
			}
			if good == nil || good.Problem != "" || good.Action != ops.CleanupActionMergedRemove {
				t.Errorf("healthy row = %+v, want no problem and %q", good, ops.CleanupActionMergedRemove)
			}

			writes := map[string]func(context.Context, ops.CleanupWriteRequest) (ops.CleanupWriteResult, error){
				"remove":          h.Client.Reads.RemoveCleanupWorktree,
				"remove-unmerged": h.Client.Reads.RemoveUnmergedCleanupWorktree,
				"delete":          h.Client.Reads.DeleteCleanupBranch,
			}
			_, statErr := os.Stat(wt)
			for name, write := range writes {
				res, err := write(ctx, ops.CleanupWriteRequest{Project: "proj", Branch: "bad"})
				if err != nil || !res.Refused || !strings.Contains(res.Message, tc.problem) || res.WorktreeRemoved {
					t.Errorf("%s = %+v, %v; want refused for %q", name, res, err, tc.problem)
				}
			}
			if _, err := os.Stat(wt); os.IsNotExist(err) != os.IsNotExist(statErr) {
				t.Errorf("folder changed by a refused write: %v", err)
			}
			if !strings.Contains(branches(t, repo), "bad") || !strings.Contains(gitIn(t, repo, "worktree", "list"), wt) {
				t.Errorf("branch or worktree record removed by a refused write")
			}
		})
	}
}

func TestCleanup_ProjectWithNoRepoAnswersEmptyAndRefusesWrites(t *testing.T) {
	store := t.TempDir()
	if err := servertest.WriteEpic(store, "proj", ""); err != nil {
		t.Fatal(err)
	}
	h := servertest.StartWithStore(t, store)
	ctx := context.Background()

	rep, err := h.Client.Reads.Cleanup(ctx, "proj")
	if err != nil || len(rep.Epics) != 0 || len(rep.Worktrees) != 0 {
		t.Errorf("report = %+v, %v; want empty", rep, err)
	}
	res, err := h.Client.Reads.DeleteCleanupBranch(ctx, ops.CleanupWriteRequest{Project: "proj", Branch: "x"})
	if err != nil || !res.Refused || !strings.Contains(res.Message, "no repo") {
		t.Errorf("delete = %+v, %v; want refused: no repo", res, err)
	}
}

func removeAll(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
}

func findWorktree(rep ops.CleanupReport, path string) *ops.CleanupWorktree {
	for i := range rep.Worktrees {
		if rep.Worktrees[i].Path == path {
			return &rep.Worktrees[i]
		}
	}
	return nil
}
