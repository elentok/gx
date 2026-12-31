package cleanup_test

import (
	"bytes"
	"context"
	"log/slog"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func branches(t *testing.T, repo string) string {
	return gitIn(t, repo, "branch", "--format=%(refname:short)")
}

func startCleanup(t *testing.T, repo string) *servertest.Harness {
	t.Helper()
	store := t.TempDir()
	if err := servertest.WriteEpic(store, "proj", ""); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepo(t, store, "proj", repo)
	return servertest.StartWithStore(t, store)
}

func commitFile(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o644); err != nil {
		t.Fatal(err)
	}
	testutil.CommitAll(t, dir, "add "+name)
}

func TestCleanupWrite_RemoveWorktreeLeavesNoFolderAndNoBranch(t *testing.T) {
	repo, wt := testutil.TempRepoWithLinkedWorktree(t, "feature-x")
	h := startCleanup(t, repo)
	if _, ok := actionsByBranch(t, h)["feature-x"]; !ok {
		t.Fatal("the report does not list feature-x before the removal")
	}

	res, err := h.Client.Reads.RemoveCleanupWorktree(context.Background(), ops.CleanupWriteRequest{Project: "proj", Branch: "feature-x"})
	if err != nil || res.Refused {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	if _, ok := actionsByBranch(t, h)["feature-x"]; ok {
		t.Error("the report still lists feature-x after the removal")
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Errorf("worktree folder still there: %v", err)
	}
	if strings.Contains(gitIn(t, repo, "worktree", "list"), "feature-x") || strings.Contains(branches(t, repo), "feature-x") {
		t.Errorf("worktree or branch left behind")
	}
}

func TestCleanupWrite_ServerLogNamesTheDeletedBranchAndCommit(t *testing.T) {
	repo := testutil.TempRepo(t)
	gitIn(t, repo, "branch", "done")
	tip := strings.TrimSpace(gitIn(t, repo, "rev-parse", "done"))
	h := startCleanup(t, repo)
	var serverLog bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&serverLog, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	res, err := h.Client.Reads.DeleteCleanupBranch(context.Background(), ops.CleanupWriteRequest{Project: "proj", Branch: "done"})
	if err != nil || res.Refused {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	if got := serverLog.String(); !strings.Contains(got, "branch=done commit="+tip) {
		t.Errorf("server log = %q, want the branch and commit %s", got, tip)
	}
}

func TestCleanupWrite_SquashMergedBranchIsDeletedWithForce(t *testing.T) {
	repo := testutil.TempRepo(t)
	trunk := strings.TrimSpace(gitIn(t, repo, "branch", "--show-current"))
	gitIn(t, repo, "switch", "-c", "squashed")
	commitFile(t, repo, "s.txt")
	gitIn(t, repo, "switch", trunk)
	gitIn(t, repo, "merge", "--squash", "squashed")
	testutil.CommitAll(t, repo, "squash")
	h := startCleanup(t, repo)

	res, err := h.Client.Reads.DeleteCleanupBranch(context.Background(), ops.CleanupWriteRequest{Project: "proj", Branch: "squashed"})
	if err != nil || res.Refused {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	if strings.Contains(branches(t, repo), "squashed") {
		t.Errorf("branch left behind")
	}
}

func TestCleanupWrite_CherryPickedBranchIsDeletedWithForce(t *testing.T) {
	repo := testutil.TempRepo(t)
	trunk := strings.TrimSpace(gitIn(t, repo, "branch", "--show-current"))
	gitIn(t, repo, "switch", "-c", "picked")
	commitFile(t, repo, "p.txt")
	sha := strings.TrimSpace(gitIn(t, repo, "rev-parse", "HEAD"))
	gitIn(t, repo, "switch", trunk)
	gitIn(t, repo, "cherry-pick", sha)
	h := startCleanup(t, repo)

	res, err := h.Client.Reads.DeleteCleanupBranch(context.Background(), ops.CleanupWriteRequest{Project: "proj", Branch: "picked"})
	if err != nil || res.Refused {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	if strings.Contains(branches(t, repo), "picked") {
		t.Errorf("branch left behind")
	}
}

func TestCleanupWrite_IterationBranchMergedIntoEpicBranchIsDeletedWithForce(t *testing.T) {
	repo := testutil.TempRepo(t)
	trunk := strings.TrimSpace(gitIn(t, repo, "branch", "--show-current"))
	gitIn(t, repo, "switch", "-c", "myepic")
	gitIn(t, repo, "switch", "-c", "ralph-loop/myepic-item-01")
	commitFile(t, repo, "i.txt")
	sha := strings.TrimSpace(gitIn(t, repo, "rev-parse", "HEAD"))
	gitIn(t, repo, "switch", "myepic")
	gitIn(t, repo, "cherry-pick", sha)
	gitIn(t, repo, "switch", trunk)
	store := t.TempDir()
	if err := servertest.WriteEpic(store, "proj", "myepic"); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store)

	res, err := h.Client.Reads.DeleteCleanupBranch(context.Background(), ops.CleanupWriteRequest{Project: "proj", Branch: "ralph-loop/myepic-item-01"})
	if err != nil || res.Refused {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	if strings.Contains(branches(t, repo), "myepic-item-01") {
		t.Errorf("branch left behind")
	}
}

func TestCleanupWrite_RefusesWhatIsNotProvenMerged(t *testing.T) {
	repo := testutil.TempRepo(t)
	trunk := strings.TrimSpace(gitIn(t, repo, "branch", "--show-current"))
	gitIn(t, repo, "switch", "-c", "extra")
	commitFile(t, repo, "x.txt")
	gitIn(t, repo, "switch", trunk)
	h := startCleanup(t, repo)

	res, err := h.Client.Reads.DeleteCleanupBranch(context.Background(), ops.CleanupWriteRequest{Project: "proj", Branch: "extra"})
	if err != nil || !res.Refused || res.Reason != ops.ReasonCleanupNotMerged {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	if !strings.Contains(branches(t, repo), "extra") {
		t.Errorf("unmerged branch deleted")
	}
}

func TestCleanupWrite_RefusesWhenTheStateChangedSinceTheScan(t *testing.T) {
	repo := testutil.TempRepo(t)
	gitIn(t, repo, "branch", "gone")
	h := startCleanup(t, repo)
	ctx := context.Background()
	if _, err := h.Client.Reads.Cleanup(ctx, "proj"); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "branch", "-d", "gone")

	res, err := h.Client.Reads.DeleteCleanupBranch(ctx, ops.CleanupWriteRequest{Project: "proj", Branch: "gone"})
	if err != nil || !res.Refused || res.Reason != ops.ReasonCleanupUnknown {
		t.Errorf("res = %+v, err = %v", res, err)
	}
}

func TestCleanupWrite_RouteMustMatchWhetherTheBranchHasAWorktree(t *testing.T) {
	repo, _ := testutil.TempRepoWithLinkedWorktree(t, "feature-x")
	gitIn(t, repo, "branch", "bare-branch")
	h := startCleanup(t, repo)
	ctx := context.Background()

	res, _ := h.Client.Reads.DeleteCleanupBranch(ctx, ops.CleanupWriteRequest{Project: "proj", Branch: "feature-x"})
	if res.Reason != ops.ReasonCleanupHasWorktree {
		t.Errorf("delete on a worktree branch = %+v", res)
	}
	res, _ = h.Client.Reads.RemoveCleanupWorktree(ctx, ops.CleanupWriteRequest{Project: "proj", Branch: "bare-branch"})
	if res.Reason != ops.ReasonCleanupNoWorktree {
		t.Errorf("remove on a branch without worktree = %+v", res)
	}
}

func TestCleanupWrite_GitsOwnReasonComesBackForARefusedRow(t *testing.T) {
	repo, wt := testutil.TempRepoWithLinkedWorktree(t, "feature-x")
	if err := os.WriteFile(filepath.Join(wt, "untracked.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := startCleanup(t, repo)

	res, err := h.Client.Reads.RemoveCleanupWorktree(context.Background(), ops.CleanupWriteRequest{Project: "proj", Branch: "feature-x"})
	if err != nil || !res.Refused || res.Reason != ops.ReasonCleanupGitRefused || !strings.Contains(res.Message, "untracked") {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	if _, err := os.Stat(wt); err != nil {
		t.Errorf("worktree gone: %v", err)
	}
	if !strings.Contains(branches(t, repo), "feature-x") {
		t.Errorf("branch deleted before its worktree went")
	}
}

func TestCleanupWrite_WaitsForTheWorktreeLock(t *testing.T) {
	repo := testutil.TempRepo(t)
	gitIn(t, repo, "branch", "waiting")
	h := startCleanup(t, repo)

	worktree.Lock.Lock()
	done := make(chan ops.CleanupWriteResult, 1)
	go func() {
		res, _ := h.Client.Reads.DeleteCleanupBranch(context.Background(), ops.CleanupWriteRequest{Project: "proj", Branch: "waiting"})
		done <- res
	}()
	select {
	case <-done:
		worktree.Lock.Unlock()
		t.Fatal("write ran while the lock was held")
	case <-time.After(300 * time.Millisecond):
	}
	if !strings.Contains(branches(t, repo), "waiting") {
		t.Error("branch deleted under the held lock")
	}
	worktree.Lock.Unlock()
	select {
	case res := <-done:
		if res.Refused {
			t.Errorf("res = %+v", res)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("write never ran after the lock was released")
	}
}

func removeUnmerged(t *testing.T, h *servertest.Harness) ops.CleanupWriteResult {
	t.Helper()
	res, err := h.Client.Reads.RemoveUnmergedCleanupWorktree(context.Background(), ops.CleanupWriteRequest{Project: "proj", Branch: "feature-x"})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestCleanupWrite_UnmergedCleanIdleWorktreeIsRemovedAndTheBranchKept(t *testing.T) {
	repo, wt := testutil.TempRepoWithLinkedWorktree(t, "feature-x")
	commitFile(t, wt, "recent.txt")
	h := startCleanup(t, repo)

	if res := removeUnmerged(t, h); res.Refused || !res.WorktreeRemoved {
		t.Fatalf("res = %+v", res)
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Errorf("worktree folder still there: %v", err)
	}
	if !strings.Contains(branches(t, repo), "feature-x") {
		t.Errorf("branch was deleted")
	}
}

func TestCleanupWrite_UnmergedDirtyWorktreeIsRefused(t *testing.T) {
	repo, wt := testutil.TempRepoWithLinkedWorktree(t, "feature-x")
	commitFile(t, wt, "recent.txt")
	if err := os.WriteFile(filepath.Join(wt, "dirty.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := startCleanup(t, repo)

	if res := removeUnmerged(t, h); !res.Refused || res.Reason != ops.ReasonCleanupDirty {
		t.Fatalf("res = %+v", res)
	}
	if _, err := os.Stat(wt); err != nil {
		t.Errorf("worktree gone: %v", err)
	}
}

func TestCleanupWrite_UnmergedWorktreeWithALiveSessionIsRefused(t *testing.T) {
	repo, wt := testutil.TempRepoWithLinkedWorktree(t, "feature-x")
	commitFile(t, wt, "recent.txt")
	store := t.TempDir()
	if err := servertest.WriteEpic(store, "proj", ""); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, servertest.WithTestHolder())
	res, err := h.Client.Sessions.Create(context.Background(), wire.CreateSessionRequest{Project: "proj", Dir: wt, Harness: string(agentfake.HarnessKind)})
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}

	if got := removeUnmerged(t, h); !got.Refused || got.Reason != ops.ReasonCleanupLive {
		t.Fatalf("res = %+v", got)
	}
	if _, err := os.Stat(wt); err != nil {
		t.Errorf("worktree gone: %v", err)
	}
	if got := actionsByBranch(t, h)["feature-x"]; got != "" {
		t.Errorf("live-session row action = %q, want none", got)
	}
}

func startCleanupWithChats(t *testing.T, repo string) *servertest.Harness {
	t.Helper()
	store := t.TempDir()
	if err := servertest.WriteEpic(store, "proj", ""); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepo(t, store, "proj", repo)
	return servertest.StartWithStore(t, store, servertest.WithTestHolder())
}

func startChat(t *testing.T, h *servertest.Harness, dir string) string {
	t.Helper()
	res, err := h.Client.Sessions.Create(context.Background(), wire.CreateSessionRequest{Project: "proj", Dir: dir, Harness: string(agentfake.HarnessKind)})
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}
	return res.Session.ID
}

func removeMerged(t *testing.T, h *servertest.Harness) ops.CleanupWriteResult {
	t.Helper()
	res, err := h.Client.Reads.RemoveCleanupWorktree(context.Background(), ops.CleanupWriteRequest{Project: "proj", Branch: "feature-x"})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestCleanupWrite_MergedWorktreeWithALiveChatIsRefusedUntilItStops(t *testing.T) {
	repo, wt := testutil.TempRepoWithLinkedWorktree(t, "feature-x")
	h := startCleanupWithChats(t, repo)
	id := startChat(t, h, wt)

	if got := removeMerged(t, h); !got.Refused || got.Reason != ops.ReasonCleanupLive {
		t.Fatalf("res = %+v", got)
	}
	if _, err := os.Stat(wt); err != nil {
		t.Errorf("worktree gone: %v", err)
	}
	if !strings.Contains(branches(t, repo), "feature-x") {
		t.Errorf("branch deleted")
	}
	if got := actionsByBranch(t, h)["feature-x"]; got != "" {
		t.Errorf("live-chat row action = %q, want none", got)
	}

	if _, err := h.Client.Sessions.Stop(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if !testutil.Poll(30*time.Second, 100*time.Millisecond, func() bool {
		return actionsByBranch(t, h)["feature-x"] == ops.CleanupActionMergedRemove
	}) {
		t.Fatal("the remove action never came back after the chat stopped")
	}
	if got := removeMerged(t, h); got.Refused {
		t.Fatalf("res = %+v", got)
	}
}

func TestCleanupWrite_MergedWorktreeWithAChatRunningElsewhereIsRemoved(t *testing.T) {
	repo, wt := testutil.TempRepoWithLinkedWorktree(t, "feature-x")
	h := startCleanupWithChats(t, repo)
	startChat(t, h, repo)

	if got := removeMerged(t, h); got.Refused {
		t.Fatalf("res = %+v", got)
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Errorf("worktree folder still there: %v", err)
	}
}

// nestedWorktree adds a worktree below wt, in a folder git ignores so that wt
// stays clean.
func nestedWorktree(t *testing.T, wt string) string {
	t.Helper()
	exclude := strings.TrimSpace(gitIn(t, wt, "rev-parse", "--path-format=absolute", "--git-path", "info/exclude"))
	if err := os.WriteFile(exclude, []byte("nested/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(wt, "nested")
	gitIn(t, wt, "worktree", "add", "--detach", nested)
	return nested
}

func TestCleanupWrite_WorktreeALiveChatIsLinkedToIsRefusedUntilTheLinkIsCleared(t *testing.T) {
	tests := []struct {
		name     string
		unmerged bool
		linkTo   func(t *testing.T, wt string) string
		remove   func(*testing.T, *servertest.Harness) ops.CleanupWriteResult
	}{
		{"merged, linked to the worktree", false, func(_ *testing.T, wt string) string { return wt }, removeMerged},
		{"unmerged, linked below the worktree", true, nestedWorktree, removeUnmerged},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, wt := testutil.TempRepoWithLinkedWorktree(t, "feature-x")
			if tt.unmerged {
				commitFile(t, wt, "recent.txt")
			}
			target := tt.linkTo(t, wt)
			h := startCleanupWithChats(t, repo)
			id := startChat(t, h, repo)
			link := func(req wire.SessionLinkWorktreeRequest) {
				t.Helper()
				res, err := h.Client.Sessions.LinkWorktree(context.Background(), req)
				if err != nil || res.Refused {
					t.Fatalf("link %+v = %+v, %v", req, res, err)
				}
			}
			link(wire.SessionLinkWorktreeRequest{ID: id, Path: target})

			if got := actionsByBranch(t, h)["feature-x"]; got != "" {
				t.Errorf("linked row action = %q, want none", got)
			}
			if got := tt.remove(t, h); !got.Refused || got.Reason != ops.ReasonCleanupLive {
				t.Fatalf("res = %+v", got)
			}
			if _, err := os.Stat(wt); err != nil {
				t.Errorf("worktree gone: %v", err)
			}

			link(wire.SessionLinkWorktreeRequest{ID: id, Clear: true})
			if got := tt.remove(t, h); got.Refused {
				t.Fatalf("after clear: res = %+v", got)
			}
			if _, err := os.Stat(wt); !os.IsNotExist(err) {
				t.Errorf("worktree folder still there: %v", err)
			}
		})
	}
}

func TestCleanupWrite_AddCodeReviewAddsOneTicketAndDropsTheRow(t *testing.T) {
	r := newEpicRig(t)
	r.ticket(t, "unlanded", "done")
	unmergedBranch(t, r.repo, "unlanded")
	r.ticket(t, "reviewed", "done")
	servertest.WriteTicketWith(t, r.store, "proj", "reviewed", "02", "code-review",
		servertest.TicketOpts{Type: "code-review", Status: "done"})
	r.age(t, "reviewed", "02-code-review.md")
	unmergedBranch(t, r.repo, "reviewed")
	h := r.start(t)
	want := map[string]bool{"proj:epic:unlanded": true, "proj:epic:reviewed": false}
	if got := canReview(allRows(t, h)); !maps.Equal(got, want) {
		t.Fatalf("rows that can add a code review = %v, want %v", got, want)
	}

	req := ops.CleanupWriteRequest{Project: "proj", Epic: "unlanded"}
	for range 2 {
		res, err := h.Client.Reads.AddCleanupCodeReview(context.Background(), req)
		if err != nil || res.Refused {
			t.Fatalf("res = %+v, err = %v", res, err)
		}
	}

	if got := reviewTickets(t, r.store, "unlanded"); got != 1 {
		t.Errorf("open code-review tickets = %d, want 1", got)
	}
	want = map[string]bool{"proj:epic:reviewed": false}
	if got := canReview(allRows(t, h)); !maps.Equal(got, want) {
		t.Errorf("rows after the write = %v, want %v", got, want)
	}
}

func canReview(rows []ops.CleanupRow) map[string]bool {
	got := map[string]bool{}
	for _, row := range rows {
		got[row.ID] = row.CanAddCodeReview
	}
	return got
}

func TestCleanupWrite_AddCodeReviewRefusesAnUnknownEpic(t *testing.T) {
	r := newEpicRig(t)
	h := r.start(t)

	res, err := h.Client.Reads.AddCleanupCodeReview(context.Background(), ops.CleanupWriteRequest{Project: "proj", Epic: "nope"})
	if err != nil || !res.Refused || res.Reason != ops.ReasonCleanupUnknown {
		t.Errorf("res = %+v, err = %v, want an unknown refusal", res, err)
	}
	if _, err := os.Stat(filepath.Join(r.store, "proj", "nope")); !os.IsNotExist(err) {
		t.Errorf("the unknown epic was written: %v", err)
	}
}

func reviewTickets(t *testing.T, store, epic string) int {
	t.Helper()
	loaded, err := tickets.Load(filepath.Join(store, "proj"))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range loaded {
		for _, tk := range e.Tickets {
			if e.Name == epic && tk.Type == string(schema.TypeCodeReview) && tk.Status == string(schema.StatusOpen) {
				n++
			}
		}
	}
	return n
}

func TestCleanupRead_ChangesNothing(t *testing.T) {
	repo, wt := testutil.TempRepoWithLinkedWorktree(t, "feature-x")
	h := startCleanup(t, repo)
	before := gitIn(t, repo, "worktree", "list") + branches(t, repo)

	if _, err := h.Client.Reads.Cleanup(context.Background(), "proj"); err != nil {
		t.Fatal(err)
	}
	if after := gitIn(t, repo, "worktree", "list") + branches(t, repo); after != before {
		t.Errorf("read changed the repo:\n%s\nvs\n%s", before, after)
	}
	if _, err := os.Stat(wt); err != nil {
		t.Errorf("worktree gone: %v", err)
	}
}
