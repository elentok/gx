package merge_test

import (
	"github.com/elentok/gx/server/wire"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

// trunkFixture is a sched fixture whose project's trunk is develop, a branch
// at main that nothing has checked out.
func trunkFixture(t *testing.T, opts servertest.TicketOpts, agentTurn func(f *schedFixture, p *servertest.Turn, id string)) *schedFixture {
	t.Helper()
	f := newSchedFixture(t, map[string]servertest.TicketOpts{"01": opts}, agentTurn)
	f.Git(t, "branch", "develop")
	servertest.SetProjectTrunk(t, f.Store, "proj", f.Repo, "develop")
	return f
}

func (f *schedFixture) rev(t *testing.T, ref string) string {
	t.Helper()
	return strings.TrimSpace(f.Git(t, "rev-parse", ref))
}

func (f *schedFixture) runEpic(t *testing.T, wait string) {
	t.Helper()
	f.RunEpic(t, wait)
}

// Large: top-level work could start or merge off the wrong branch, which needs real branches and a real merge.
func TestTrunk_TopLevelWorkStartsFromAndMergesOnTrunk(t *testing.T) {
	t.Parallel()
	f := trunkFixture(t, servertest.TicketOpts{}, func(_ *schedFixture, p *servertest.Turn, id string) { commitWork(t, p, id) })
	main := f.rev(t, "main")
	develop := f.rev(t, "develop")

	f.runEpic(t, wire.EventRootCompleted)

	if body := servertest.ReadFile(t, f.TicketFile(t, "01")); !strings.Contains(body, "resolved_base: develop@"+develop) {
		t.Errorf("ticket lacks resolved_base develop@%s:\n%s", develop, body)
	}
	if got := f.rev(t, "develop"); got != f.rev(t, schedEpic) {
		t.Errorf("develop at %s, want the feature branch tip", got)
	}
	if got := f.rev(t, "main"); got != main {
		t.Errorf("main moved to %s", got)
	}
}

// Large: an explicit base could also move the merge target, which needs real branches and a real merge.
func TestTrunk_ExplicitBaseMovesOnlyTheStart(t *testing.T) {
	t.Parallel()
	f := trunkFixture(t, servertest.TicketOpts{Base: "release-1.2"}, func(_ *schedFixture, p *servertest.Turn, id string) { commitWork(t, p, id) })
	f.Git(t, "branch", "release-1.2")
	release := f.rev(t, "release-1.2")
	developBefore := f.rev(t, "develop")

	f.runEpic(t, wire.EventRootCompleted)

	if body := servertest.ReadFile(t, f.TicketFile(t, "01")); !strings.Contains(body, "resolved_base: release-1.2@"+release) {
		t.Errorf("ticket lacks resolved_base release-1.2@%s:\n%s", release, body)
	}
	// The range is the derived target's (develop), not the explicit base's.
	md := tickets.LoadEpicTicketMD(filepath.Join(f.Store, "proj", schedEpic))
	if md.RangeBase != developBefore || md.RangeTip != f.rev(t, schedEpic) {
		t.Errorf("range = %s..%s, want %s..%s", md.RangeBase, md.RangeTip, developBefore, f.rev(t, schedEpic))
	}
	if got := f.rev(t, "develop"); got != f.rev(t, schedEpic) {
		t.Errorf("develop at %s, want the feature branch tip", got)
	}
	if got := f.rev(t, "release-1.2"); got != release {
		t.Errorf("release-1.2 moved to %s", got)
	}
}

// Large: a trunk edited after the claim could be ignored, which needs real branches and a real merge.
func TestTrunk_EditedBetweenClaimAndMergingMergesOnTheNewTrunk(t *testing.T) {
	t.Parallel()
	f := trunkFixture(t, servertest.TicketOpts{}, func(f *schedFixture, p *servertest.Turn, id string) {
		commitWork(t, p, id)
		f.Git(t, "branch", "next", "develop")
		servertest.SetProjectTrunk(t, f.Store, "proj", f.Repo, "next")
	})
	develop := f.rev(t, "develop")

	f.runEpic(t, wire.EventRootCompleted)

	if got := f.rev(t, "next"); got != f.rev(t, schedEpic) {
		t.Errorf("next at %s, want the feature branch tip", got)
	}
	if got := f.rev(t, "develop"); got != develop {
		t.Errorf("old trunk develop moved to %s", got)
	}
}

// Large: a diverged new trunk could be merged without a rebase pause, which needs real branches and a real merge.
func TestTrunk_DivergedNewTrunkNeedsRebase(t *testing.T) {
	t.Parallel()
	f := trunkFixture(t, servertest.TicketOpts{}, func(f *schedFixture, p *servertest.Turn, id string) {
		commitWork(t, p, id)
		// Past the cap, the non-ff pauses the root rather than forking a merge ticket.
		for _, mid := range []string{"02", "03", "04"} {
			servertest.WriteTicketWith(t, f.Store, "proj", schedEpic, mid, "t", servertest.TicketOpts{Type: "merge", Status: "done"})
		}
		f.Git(t, "checkout", "-q", "-b", "next", "develop")
		testutil.WriteFile(t, f.Repo, "next.txt", "next")
		testutil.CommitAll(t, f.Repo, "next moves on")
		f.Git(t, "checkout", "-q", "main")
		servertest.SetProjectTrunk(t, f.Store, "proj", f.Repo, "next")
	})

	f.runEpic(t, wire.EventRootPaused)

	if got := strings.TrimSpace(f.Git(t, "log", "-1", "--format=%s", "next")); got != "next moves on" {
		t.Errorf("next head = %q, want it untouched", got)
	}
}

// trunkDeletedMidRun is a one-ticket epic whose trunk develop is deleted while
// the agent works. It returns develop's tip and a count of chat text sent.
func trunkDeletedMidRun(t *testing.T, autoMerge bool) (f *schedFixture, develop string, chatCount func(string) int) {
	t.Helper()
	chatCfg, chatCount := chatRecorder(t)
	f = newSchedFixture(t, map[string]servertest.TicketOpts{"01": {}}, func(f *schedFixture, p *servertest.Turn, id string) {
		commitWork(t, p, id)
		f.Git(t, "branch", "-D", "develop")
	}, chatCfg)
	f.Git(t, "branch", "develop")
	if autoMerge {
		servertest.SetProjectTrunk(t, f.Store, "proj", f.Repo, "develop")
	} else {
		servertest.SetProjectTrunkNoAutoMerge(t, f.Store, "proj", f.Repo, "develop")
	}
	return f, f.rev(t, "develop"), chatCount
}

// Large: a trunk deleted before the merge could lose the ticket's work, which needs real branches and a real merge.
func TestTrunkMissingAtMerging_TicketMergesOnItsRootAndTheRootPauses(t *testing.T) {
	t.Parallel()
	f, develop, chatCount := trunkDeletedMidRun(t, true)
	f.runEpic(t, wire.EventRootPaused)

	if body := servertest.ReadFile(t, f.TicketFile(t, "01")); !strings.Contains(body, "status: done") {
		t.Errorf("ticket did not merge on its root's branch:\n%s", body)
	}
	if got := f.Git(t, "show", schedEpic+":01.txt"); got != "01" {
		t.Errorf("%s:01.txt = %q, want the ticket's work", schedEpic, got)
	}
	if got := f.rev(t, "main"); got != develop {
		t.Errorf("main moved to %s", got)
	}
	if waitForChat(chatCount, "the trunk branch is missing: project") == 0 {
		t.Errorf("no root pause with reason trunk-missing reached chat")
	}
	if slices.Contains(f.H.Server.Merger().LockedTrunks(), "") {
		t.Errorf("a merge locked on an empty target")
	}
}

// Large: auto-merge off could still pause on a missing trunk, which needs real branches and the scheduler.
func TestTrunkMissingAtMerging_AutoMergeOffIsNotPaused(t *testing.T) {
	t.Parallel()
	f, _, _ := trunkDeletedMidRun(t, false)
	f.runEpic(t, wire.EventRootCompleted)

	if body := servertest.ReadFile(t, f.TicketFile(t, "01")); !strings.Contains(body, "status: done") {
		t.Errorf("ticket not done:\n%s", body)
	}
	if slices.Contains(f.H.Server.Merger().LockedTrunks(), "") {
		t.Errorf("a merge locked on an empty target")
	}
}
