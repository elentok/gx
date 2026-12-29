package cleanup_test

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/cleanupscan"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/ticketgit"
)

// idleCommit commits a file with a date outside the scan's active window.
func idleCommit(t *testing.T, repo, name string) {
	t.Helper()
	old := time.Now().Add(-30 * 24 * time.Hour).Format(time.RFC3339)
	t.Setenv("GIT_AUTHOR_DATE", old)
	t.Setenv("GIT_COMMITTER_DATE", old)
	commitFile(t, repo, name)
}

func startAgentFixture(t *testing.T, withUnresolved bool) *servertest.Harness {
	t.Helper()
	repo, store := testutil.TempRepo(t), t.TempDir()
	trunk := strings.TrimSpace(gitIn(t, repo, "branch", "--show-current"))
	if withUnresolved {
		gitIn(t, repo, "switch", "-c", "unresolved")
		idleCommit(t, repo, "u.txt")
		gitIn(t, repo, "switch", trunk)
		servertest.WriteCompleteEpic(t, store, "pending")
	} else {
		servertest.WriteTicket(t, store, "proj", "open-epic", "01", "first", "")
	}
	gitIn(t, repo, "switch", "-c", "safe")
	idleCommit(t, repo, "s.txt")
	gitIn(t, repo, "switch", trunk)
	gitIn(t, repo, "merge", "--ff-only", "safe")
	servertest.SetProjectRepo(t, store, "proj", repo)
	return servertest.StartWithStore(t, store)
}

func TestCleanupAgent_PromptNamesOnlyTheAgentGroup(t *testing.T) {
	h := startAgentFixture(t, true)

	res, err := h.Client.Reads.StartCleanupAgent(context.Background(), ops.CleanupWriteRequest{Project: "proj"})
	if err != nil || res.Refused || res.Address == "" {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	files, _ := filepath.Glob(filepath.Join(h.TicketStore, "proj", "one-offs", "issues", "*.md"))
	if len(files) != 1 {
		t.Fatalf("one-off tickets = %v", files)
	}
	raw, _ := os.ReadFile(files[0])
	got := string(raw)
	for _, want := range []string{"/gx-cleanup", "- unresolved", "- pending"} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "- safe") {
		t.Errorf("prompt names the safe-case branch:\n%s", got)
	}
}

func TestCleanupAgent_RefusesWhenNothingIsForTheAgent(t *testing.T) {
	h := startAgentFixture(t, false)

	res, err := h.Client.Reads.StartCleanupAgent(context.Background(), ops.CleanupWriteRequest{Project: "proj"})
	if err != nil || !res.Refused || res.Reason != ops.ReasonCleanupNothingForAgent {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
}

func TestCleanupAgent_ARepeatPressDoesNotStartASecond(t *testing.T) {
	h := startAgentFixture(t, true)
	ctx := context.Background()

	// Keep the first ticket queued while we reproduce a partially written
	// commondir file without racing the real worktree setup.
	if res, err := h.Client.Queue.Pause(ctx); err != nil || res.Refused {
		t.Fatalf("pause queue: %+v, %v", res, err)
	}
	first, err := h.Client.Reads.StartCleanupAgent(ctx, ops.CleanupWriteRequest{Project: "proj"})
	if err != nil || first.Refused || first.Address == "" {
		t.Fatalf("first: %+v, %v", first, err)
	}
	repo := ticketgit.ProjectRepoRoot(h.TicketStore, "proj")
	worktree := filepath.Join(t.TempDir(), "starting")
	gitIn(t, repo, "worktree", "add", "--detach", worktree)
	commonDir := filepath.Join(repo, ".git", "worktrees", "starting", "commondir")
	if err := os.Truncate(commonDir, 0); err != nil {
		t.Fatal(err)
	}
	// The server holds the first press's scan, so a direct one shows the breakage.
	if _, err := cleanupscan.ScanIn(h.TicketStore, repo); err == nil || !strings.Contains(err.Error(), "commondir") {
		t.Fatalf("cleanup scan: %v, want the incomplete worktree error", err)
	}
	res, err := h.Client.Reads.StartCleanupAgent(ctx, ops.CleanupWriteRequest{Project: "proj"})
	if err != nil || !res.Refused || res.Reason != wire.ReasonDuplicateLive || res.Address != first.Address {
		t.Fatalf("second: %+v, %v", res, err)
	}
}

func TestCleanupAgent_ReportLeavesAPullRequestEpicAlone(t *testing.T) {
	repo, store := testutil.TempRepo(t), t.TempDir()
	trunk := strings.TrimSpace(gitIn(t, repo, "branch", "--show-current"))
	gitIn(t, repo, "switch", "-c", "pending")
	idleCommit(t, repo, "p.txt")
	gitIn(t, repo, "switch", trunk)
	servertest.WriteCompleteEpic(t, store, "pending")
	if err := epicstamp.StampEpicFields(filepath.Join(store, "proj", "pending"), map[string]any{
		"pr_number": 7, "pr_url": "https://github.com/o/r/pull/7",
	}); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store)

	rep, err := h.Client.Reads.Cleanup(context.Background(), "proj")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range rep.Epics {
		got["epic "+e.Name] = e.Action
	}
	for _, wt := range rep.Worktrees {
		got["branch "+wt.Branch] = wt.Action
	}
	want := map[string]string{"epic pending": "", "branch pending": ""}
	if !maps.Equal(got, want) {
		t.Errorf("actions = %q, want %q", got, want)
	}
}

func TestCleanupAgent_ReportMarksTheAgentGroup(t *testing.T) {
	h := startAgentFixture(t, true)

	rep, err := h.Client.Reads.Cleanup(context.Background(), "proj")
	if err != nil {
		t.Fatal(err)
	}
	marked := map[string]bool{}
	for _, wt := range rep.Worktrees {
		if wt.Action == ops.CleanupActionAgent {
			marked[wt.Branch] = true
		}
	}
	for _, e := range rep.Epics {
		if e.Action == ops.CleanupActionAgent {
			marked[e.Name] = true
		}
	}
	if len(marked) != 2 || !marked["unresolved"] || !marked["pending"] {
		t.Errorf("agent group = %v", marked)
	}
}
