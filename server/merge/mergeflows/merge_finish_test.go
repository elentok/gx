package mergeflows_test

import (
	"context"
	"github.com/elentok/gx/server/wire"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
)

// runMergeTicket runs the merge ticket to its first settle and returns it.
func runMergeTicket(t *testing.T, turn func(f *schedFixture, cwd string) string) (*schedFixture, schema.Ticket) {
	t.Helper()
	f, _ := newMergeFixtureWith(t, func(f *schedFixture, cwd string, _ int) string { return turn(f, cwd) })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	for {
		select {
		case <-ctx.Done():
			t.Fatal("merge ticket never settled")
		case ev := <-evs:
			if ev.Type != wire.EventTicketDone && ev.Type != wire.EventIterationPaused {
				continue
			}
			tk, err := schema.ParseTicket(f.TicketFile(t, "01"))
			if err != nil {
				t.Fatal(err)
			}
			f.assertFeatureKept(t, "settle")
			return f, tk
		}
	}
}

// advanceTrunk commits name on the repo's own checkout, the trunk.
func advanceTrunk(t *testing.T, f *schedFixture, name, content string) {
	t.Helper()
	testutil.WriteFile(t, f.Repo, name, content)
	testutil.CommitAll(t, f.Repo, "trunk "+name)
}

func assertFixturePaused(t *testing.T, f *schedFixture, tk schema.Ticket, status schema.Status, kind events.Kind, reason string) {
	t.Helper()
	assertPaused(t, tk, legacyClass(status), schema.ParsePauseReason(string(kind)))
	if t.Failed() {
		t.Fatalf("ticket:\n%s", servertest.ReadFile(t, f.TicketFile(t, "01")))
	}
	if body := servertest.ReadFile(t, f.TicketFile(t, "01")); !strings.Contains(body, reason) {
		t.Errorf("ticket lacks reason %q:\n%s", reason, body)
	}
}

// dropClaimTip resets the epic in cwd onto a parentless commit, so it no longer
// holds the trunk tip the merge ticket was claimed at.
func dropClaimTip(t *testing.T, cwd string) {
	t.Helper()
	orphan := gitOut(t, cwd, "commit-tree", "HEAD^{tree}", "-m", "orphan")
	gitOut(t, cwd, "reset", "--hard", strings.TrimSpace(orphan))
}

// Large: the finish check could pause a merge ticket because the trunk moved on, which needs a real trunk that moves and a real feature worktree.
func TestMergeFinish_TrunkMovedPastTheClaimTipStillFinishesDone(t *testing.T) {
	t.Parallel()
	_, tk := runMergeTicket(t, func(f *schedFixture, _ string) string {
		advanceTrunk(t, f, "trunk.txt", "moved on")
		return "finished"
	})
	if tk.Status != schema.StatusDone {
		t.Errorf("status = %s, want done", tk.Status)
	}
}

// Large: the finish check could accept an epic that lost the claim tip, which needs a real branch reset in the feature worktree.
func TestMergeFinish_EpicLackingTheClaimTipPausesStuck(t *testing.T) {
	t.Parallel()
	f, tk := runMergeTicket(t, func(_ *schedFixture, cwd string) string {
		dropClaimTip(t, cwd)
		return "finished"
	})
	assertFixturePaused(t, f, tk, schema.StatusLegacyRepair, events.IterationError, "is not an ancestor of "+schedEpic)
}

// Large: the finish check could accept a ticket whose rebase is still stopped on a conflict, which needs a real conflicted rebase.
func TestMergeFinish_RebaseInProgressPausesStuck(t *testing.T) {
	t.Parallel()
	f, tk := runMergeTicket(t, func(f *schedFixture, cwd string) string {
		testutil.WriteFile(t, cwd, "x.txt", "epic")
		testutil.CommitAll(t, cwd, "epic x")
		advanceTrunk(t, f, "x.txt", "trunk")
		trunk := gitOut(t, f.Repo, "branch", "--show-current")
		if out, err := exec.Command("git", "-C", cwd, "rebase", trunk).CombinedOutput(); err == nil {
			t.Fatalf("rebase did not stop on a conflict:\n%s", out)
		}
		return "finished"
	})
	assertFixturePaused(t, f, tk, schema.StatusLegacyRepair, events.IterationError, "rebase still in progress")
}

// Large: a merge agent that reports asking could be treated as finished, which needs a real merge ticket run in the feature worktree.
func TestMergeFinish_SelfReportedAskingPausesAsking(t *testing.T) {
	t.Parallel()
	f, tk := runMergeTicket(t, func(*schedFixture, string) string { return "asking" })
	assertFixturePaused(t, f, tk, schema.StatusLegacyAnswer, events.SelfReported, "")
}

// Large: a merge agent that stops without a report could be treated as finished, which needs a real merge ticket run in the feature worktree.
func TestMergeFinish_AgentStoppingWithoutAReportPausesStuck(t *testing.T) {
	t.Parallel()
	f, tk := runMergeTicket(t, func(*schedFixture, string) string { return "" })
	assertFixturePaused(t, f, tk, schema.StatusLegacyRepair, events.MergeUnreported, "without reporting")
}

// reportMergeFinishedLate is the paused merge agent reporting finished after
// its pause, and the store rescan that follows.
func reportMergeFinishedLate(t *testing.T, f *schedFixture) {
	t.Helper()
	var pause runlog.Event
	waitFor(t, func() bool {
		var ok bool
		pause, ok = runlog.LatestPauseEvent(filepath.Join(f.Store, "proj"), schedEpic, "01")
		return ok
	})
	if err := schema.UpdateTicket(f.TicketFile(t, "01"), func(tk *schema.Ticket) {
		tk.IterationStatus = schema.IterationStatusFinished
		tk.IterationFinishedAt = pause.Time.Add(time.Second)
	}); err != nil {
		t.Fatal(err)
	}
	if err := f.H.Client.Tickets.Changed(context.Background(), "proj:"+schedEpic+"/01"); err != nil {
		t.Fatal(err)
	}
}

func lateFinishReason(t *testing.T, f *schedFixture) (string, bool) {
	t.Helper()
	hist, err := f.H.Client.Reads.History(context.Background(), "proj:"+schedEpic+"/01")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range hist.Events {
		if e.Type == string(events.LateFinishAdopted) {
			return e.Reason, true
		}
	}
	return "", false
}

// The trunk moves past the claim tip during the turn: that alone must not keep the ticket paused.
// Large: a late finish could stay paused for good, or fail once the trunk moved on, which needs a real merge ticket and a real trunk that moved.
func TestLateFinish_MergeUnreportedClosesDoneAfterTrunkMovesRecordingWhyAndKeepingTheFeature(t *testing.T) {
	t.Parallel()
	f, _ := runMergeTicket(t, func(f *schedFixture, _ string) string {
		advanceTrunk(t, f, "trunk.txt", "moved on")
		return ""
	})
	reportMergeFinishedLate(t, f)
	waitStatus(t, f.TicketFile(t, "01"), schema.StatusDone)
	var reason string
	waitFor(t, func() bool {
		var ok bool
		reason, ok = lateFinishReason(t, f)
		return ok
	})
	if !strings.Contains(reason, "closed merge") {
		t.Errorf("reason = %q, want closed merge", reason)
	}
	f.assertFeatureKept(t, "late finish")
}

// Large: a late finish could close a merge ticket whose epic lost the claim tip, which needs a real branch reset in the feature worktree.
func TestLateFinish_MergeUnreportedStaysPausedWhileChecksFail(t *testing.T) {
	t.Parallel()
	f, _ := runMergeTicket(t, func(_ *schedFixture, cwd string) string {
		dropClaimTip(t, cwd)
		return ""
	})
	reportMergeFinishedLate(t, f)
	time.Sleep(300 * time.Millisecond) // negative wait: a done status would land within a few polls
	tk, err := schema.ParseTicket(f.TicketFile(t, "01"))
	if err != nil {
		t.Fatal(err)
	}
	assertPaused(t, tk, schema.PauseClassRepair, schema.PauseMergeUnreported)
	if reason, ok := lateFinishReason(t, f); ok {
		t.Errorf("history has late-finish-adopted: %s", reason)
	}
}
