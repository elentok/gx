// Package prupdateflows tests, through a running server, how gx brings a
// conflicting pull request's branch up to date.
package prupdateflows

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/merge"
	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/schema"
)

func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	ghfake.Warm()
	code := m.Run()
	servertest.RemoveFakeCodex()
	os.Exit(code)
}

func start(t *testing.T) *rigs.PRFlow {
	t.Helper()
	return rigs.StartPRFlow(t, rigs.PRFlowOpts{Paused: true})
}

func originTip(t *testing.T, f *rigs.PRFlow) string {
	t.Helper()
	return testutil.GitOutput(t, f.Origin.Bare, "rev-parse", "epic-a")
}

// finishWith marks the ticket done, with resolution as its Resolution section.
func finishWith(t *testing.T, f *rigs.PRFlow, path, status, resolution string) {
	t.Helper()
	raw := strings.Replace(servertest.ReadFile(t, path), "status: "+status, "status: done", 1)
	if resolution != "" {
		raw += "\n## Resolution\n\n" + resolution + "\n"
	}
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	f.Rescan(t)
}

// foreignTicket writes a done ticket of typ whose agent hit foreign commits.
func foreignTicket(t *testing.T, f *rigs.PRFlow, typ string) {
	t.Helper()
	servertest.WriteTicketWith(t, f.Store, "proj", "epic-a", "02", "push", servertest.TicketOpts{Type: typ, Status: "done"})
	finishWith(t, f, filepath.Join(f.EpicDir(), "issues", "02-push.md"), "done", "Outcome: foreign-conflict")
}

func assertBlock(t *testing.T, f *rigs.PRFlow, kind schema.PauseReason) string {
	t.Helper()
	e := tickets.LoadEpicTicketMD(f.EpicDir())
	if e.MergeBlockKind != string(kind) || (kind != "") != (e.MergeBlockReason != "") {
		t.Fatalf("block = %q %q, want %q", e.MergeBlockKind, e.MergeBlockReason, kind)
	}
	return e.MergeBlockReason
}

func assertNoTickets(t *testing.T, f *rigs.PRFlow) {
	t.Helper()
	if n := len(f.MergeTickets()); n != 0 {
		t.Errorf("merge tickets = %d, want none", n)
	}
}

func TestCleanRebasePushesWithNoTicket(t *testing.T) {
	f := start(t)
	f.PRBranch(t, "trunk.txt")
	f.ConflictingPR(t, "CONFLICTING")
	f.Tick(t)
	f.AssertRebased(t)
	assertBlock(t, f, "")
	assertNoTickets(t, f)
}

func TestTrunkConflictForksOneMergeTicketAndPushesNothing(t *testing.T) {
	f := start(t)
	f.PRBranch(t, "epic.txt")
	remote := originTip(t, f)
	// A local commit gx has not pushed: the branch tip and origin's differ.
	servertest.RunGitIn(t, f.Origin.Local, "checkout", "-q", "epic-a")
	testutil.WriteFile(t, f.Origin.Local, "local.txt", "local\n")
	testutil.CommitAll(t, f.Origin.Local, "Write local.txt")
	before := testutil.GitOutput(t, f.Origin.Local, "rev-parse", "HEAD")
	servertest.RunGitIn(t, f.Origin.Local, "checkout", "-q", "main")
	f.ConflictingPR(t, "CONFLICTING")
	f.Tick(t)
	f.Tick(t)

	got := f.MergeTickets()
	if len(got) != 1 {
		t.Fatalf("merge tickets = %d, want exactly 1 while it is open", len(got))
	}
	body := servertest.ReadFile(t, got[0].Path)
	for _, want := range []string{"— Merge epic-a onto origin/main\n", "up to date with origin/epic-a", "git rebase --abort", "Never push"} {
		if !strings.Contains(body, want) {
			t.Errorf("ticket lacks %q:\n%s", want, body)
		}
	}
	if tip, restore, ok := merge.ParsePRTips(body); !ok || tip != remote || restore != before {
		t.Errorf("ParsePRTips = %q, %q, %v, want %q, %q, true", tip, restore, ok, remote, before)
	}
	if now := originTip(t, f); now != remote {
		t.Errorf("origin epic-a = %s, want it unmoved at %s", now, remote)
	}
}

func TestStackedEpicsMergeTicketNamesTheStartingPoint(t *testing.T) {
	f := start(t)
	repo := f.Origin.Local
	point := testutil.GitOutput(t, repo, "commit-tree", "main^{tree}", "-p", "main", "-m", "first epic\n\nRalph-Loop-Ticket: first/01")
	testutil.GitOutput(t, repo, "update-ref", "refs/heads/epic-a", point)
	testutil.GitOutput(t, repo, "update-ref", "refs/gx/squashed/first", point)
	f.CommitOn(t, "epic-a", "epic.txt", "epic\n")
	f.CommitOn(t, "main", "epic.txt", "trunk\n")
	f.ConflictingPR(t, "CONFLICTING")
	f.Tick(t)

	got := f.MergeTickets()
	if len(got) != 1 {
		t.Fatalf("merge tickets = %d, want 1", len(got))
	}
	body := servertest.ReadFile(t, got[0].Path)
	if want := "git rebase --onto origin/main " + point; !strings.Contains(body, want) {
		t.Errorf("ticket lacks %q:\n%s", want, body)
	}
}

func TestForeignConflictPausesWithNoTicket(t *testing.T) {
	f := start(t)
	f.PRBranch(t, "trunk.txt")
	// Someone else's push and a local commit write the same file.
	pushed := originTip(t, f)
	f.CommitOn(t, "epic-a", "epic.txt", "theirs\n")
	servertest.RunGitIn(t, f.Origin.Local, "checkout", "-q", "epic-a")
	servertest.RunGitIn(t, f.Origin.Local, "reset", "-q", "--hard", pushed)
	testutil.WriteFile(t, f.Origin.Local, "epic.txt", "ours\n")
	testutil.CommitAll(t, f.Origin.Local, "Write epic.txt")
	servertest.RunGitIn(t, f.Origin.Local, "checkout", "-q", "main")
	f.ConflictingPR(t, "CONFLICTING")
	f.Tick(t)

	reason := assertBlock(t, f, schema.PausePRForeignConflict)
	for _, want := range []string{"epic.txt", "Resolve it by hand, then retry the rebase"} {
		if !strings.Contains(reason, want) {
			t.Errorf("reason %q lacks %q", reason, want)
		}
	}
	assertNoTickets(t, f)
}

func TestDirtyFeatureWorktreePausesNeedsRebase(t *testing.T) {
	f := start(t)
	f.PRBranch(t, "trunk.txt")
	if err := f.H.Server.Merger().EnsureFeatureWorktree("proj", "epic-a", f.Origin.Local); err != nil {
		t.Fatal(err)
	}
	// The epic branch's worktree is the last one listed.
	list := testutil.GitOutput(t, f.Origin.Local, "worktree", "list", "--porcelain")
	dir, _, _ := strings.Cut(list[strings.LastIndex(list, "worktree ")+len("worktree "):], "\n")
	testutil.WriteFile(t, dir, "notes.txt", "draft\n")
	f.ConflictingPR(t, "CONFLICTING")
	f.Tick(t)

	if reason := assertBlock(t, f, schema.PauseNeedsRebase); !strings.Contains(reason, "notes.txt") {
		t.Errorf("reason = %q, want it to name notes.txt", reason)
	}
}

func TestFetchFailureLeavesTheEpicForTheNextTick(t *testing.T) {
	f := start(t)
	f.PRBranch(t, "trunk.txt")
	servertest.RunGitIn(t, f.Origin.Local, "config", "remote.origin.uploadpack", "false")
	f.ConflictingPR(t, "CONFLICTING")
	f.Tick(t)
	assertBlock(t, f, "")
	assertNoTickets(t, f)
}

func TestNoRebaseWhileACIFixTicketIsPending(t *testing.T) {
	f := start(t)
	f.PRBranch(t, "trunk.txt")
	tip := originTip(t, f)
	servertest.WriteTicketWith(t, f.Store, "proj", "epic-a", "02", "fix", servertest.TicketOpts{Type: "ci-fix"})
	f.ConflictingPR(t, "CONFLICTING")
	f.Tick(t)
	if now := originTip(t, f); now != tip {
		t.Fatalf("origin epic-a = %s while a ci-fix is pending, want %s", now, tip)
	}
	finishWith(t, f, filepath.Join(f.EpicDir(), "issues", "02-fix.md"), "open", "")
	f.Tick(t)
	f.AssertRebased(t)
}

// Guards the tests that finish merge tickets by writing their files.
func TestForkedMergeTicketStaysUnclaimed(t *testing.T) {
	f := start(t)
	f.PRBranch(t, "epic.txt")
	f.ConflictingPR(t, "CONFLICTING")
	for range 3 {
		f.Tick(t)
		f.H.Server.Scheduler().ClaimNext()
	}
	got := f.MergeTickets()
	if len(got) != 1 || got[0].Status != string(schema.StatusOpen) {
		t.Fatalf("merge tickets = %+v, want one still open", got)
	}
}

// Large: an unknown, behind or clean PR could fork a fix ticket; only the watcher acting on the ticket store shows it.
func TestUnknownBehindAndCleanForkNothing(t *testing.T) {
	for _, mergeable := range []string{"UNKNOWN", "BEHIND", "MERGEABLE"} {
		f := rigs.StartPRFlow(t, rigs.PRFlowOpts{})
		f.ConflictingPR(t, mergeable)
		f.Tick(t)
		assertNoTickets(t, f)
	}
}

// threeFinishedMerges conflicts the PR with trunk and finishes three merge
// tickets, then ticks once more so the cap pauses the epic.
func threeFinishedMerges(t *testing.T, f *rigs.PRFlow) {
	t.Helper()
	f.PRBranch(t, "epic.txt")
	f.ConflictingPR(t, "CONFLICTING")
	for i := 1; i <= 3; i++ {
		f.Tick(t)
		got := f.MergeTickets()
		if len(got) != i {
			t.Fatalf("after conflict %d: merge tickets = %d, want %d", i, len(got), i)
		}
		finishWith(t, f, got[i-1].Path, got[i-1].Status, "")
	}
	f.Tick(t)
}

func TestThreeMergeTicketsThenNeedsRebase(t *testing.T) {
	f := start(t)
	threeFinishedMerges(t, f)
	f.Tick(t)
	if n := len(f.MergeTickets()); n != 3 {
		t.Errorf("merge tickets = %d, want 3 at the cap", n)
	}
	assertBlock(t, f, schema.PauseNeedsRebase)
}

func TestForeignConflictOutcomeStoresTheBlock(t *testing.T) {
	for _, typ := range []string{"merge", "ci-fix"} {
		t.Run(typ, func(t *testing.T) {
			f := rigs.StartPRFlow(t, rigs.PRFlowOpts{})
			foreignTicket(t, f, typ)
			f.ConflictingPR(t, "MERGEABLE")
			f.Tick(t)
			assertBlock(t, f, schema.PausePRForeignConflict)
		})
	}
}

func TestRetryThatRebasesCleanlyClearsTheBlockForGood(t *testing.T) {
	f := start(t)
	f.PRBranch(t, "trunk.txt")
	servertest.WriteTicketWith(t, f.Store, "proj", "epic-a", "01", "root", servertest.TicketOpts{Status: "done"})
	// An older agent's foreign conflict, which the person has since resolved.
	foreignTicket(t, f, "ci-fix")
	f.ConflictingPR(t, "MERGEABLE")
	f.Tick(t)
	assertBlock(t, f, schema.PausePRForeignConflict)

	res, err := f.H.Client.Tickets.EpicMerge(context.Background(), "proj:epic-a")
	if err != nil || !res.Rebased || res.Refused || res.MergeTicket != "" {
		t.Fatalf("retry = %+v, %v; want rebased with no ticket", res, err)
	}
	f.AssertRebased(t)
	f.Tick(t)
	assertBlock(t, f, "")
	entries, err := prflow.Read(f.EpicDir())
	if err != nil || len(entries) == 0 || entries[0].Kind != prflow.KindRebaseRetried {
		t.Errorf("activity = %+v, %v, want a retried rebase first", entries, err)
	}
}

func TestRetryKeepsTheBlockWhenTheFetchFails(t *testing.T) {
	f := start(t)
	f.PRBranch(t, "trunk.txt")
	servertest.WriteTicketWith(t, f.Store, "proj", "epic-a", "01", "root", servertest.TicketOpts{Status: "done"})
	if err := epicstamp.StampEpicFields(f.EpicDir(), map[string]any{"land_block_kind": string(schema.PauseNeedsRebase), "land_block_reason": "stuck"}); err != nil {
		t.Fatal(err)
	}
	f.ConflictingPR(t, "MERGEABLE")
	servertest.RunGitIn(t, f.Origin.Local, "config", "remote.origin.uploadpack", "false")

	if res, err := f.H.Client.Tickets.EpicMerge(context.Background(), "proj:epic-a"); err == nil {
		t.Errorf("retry = %+v, nil; want the fetch error", res)
	}
	assertBlock(t, f, schema.PauseNeedsRebase)
}

func TestRetryOnABlockedPREpicForksATrunkTicketPastTheCap(t *testing.T) {
	f := start(t)
	threeFinishedMerges(t, f)
	assertBlock(t, f, schema.PauseNeedsRebase)
	for _, tk := range tickets.LoadEpicAt(f.EpicDir()).Tickets {
		if tk.Status != string(schema.StatusDone) {
			finishWith(t, f, tk.Path, tk.Status, "")
		}
	}
	res, err := f.H.Client.Tickets.EpicMerge(context.Background(), "proj:epic-a")
	if err != nil || res.Refused || res.MergeTicket == "" {
		t.Fatalf("retry = %+v, %v; want a forked merge ticket", res, err)
	}
	got := f.MergeTickets()
	if len(got) != 4 {
		t.Fatalf("merge tickets = %d, want 4", len(got))
	}
	last := got[3]
	if body := servertest.ReadFile(t, last.Path); !strings.Contains(body, "onto origin/main") || !last.Manual {
		t.Errorf("ticket is not a manual PR-mode merge ticket:\n%s", body)
	}
	if e := tickets.LoadEpicTicketMD(f.EpicDir()); !e.MergedAt.IsZero() || e.MergeBlockKind != "" {
		t.Errorf("epic merged_at=%v block=%q, want unmerged with the block cleared", e.MergedAt, e.MergeBlockKind)
	}
}
