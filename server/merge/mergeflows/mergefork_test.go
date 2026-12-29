package mergeflows_test

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
)

// moveMain commits on main in repo, so a branch cut before it no longer fast-forwards.
func moveMain(t *testing.T, repo, name string) {
	t.Helper()
	testutil.WriteFile(t, repo, "main-"+name+".txt", name)
	testutil.CommitAll(t, repo, "main moves on "+name)
}

func isMergeTurn(p *servertest.Turn) bool { return strings.HasPrefix(p.Text, "/gx-merge ") }

// rebaseAndFinish is a merge ticket's turn: rebase the epic, checked out in
// p.Cwd, onto main and report finished.
func rebaseAndFinish(t *testing.T, store string, p *servertest.Turn) {
	t.Helper()
	gitOut(t, p.Cwd, "rebase", "-q", "main")
	a, err := tickets.ParseAddress(p.Address, tickets.AddressContext{})
	if err != nil {
		t.Error(err)
		return
	}
	files, _ := filepath.Glob(filepath.Join(store, a.Project, a.Epic, "issues", a.ID+"-*.md"))
	if len(files) != 1 {
		t.Errorf("ticket %s files = %v", p.Address, files)
		return
	}
	reportIteration(t, files[0], "finished")
}

// forkFixture is a schedFixture whose epic's land is a non-ff: ticket 01's
// turn moves main on. Any other epic's ticket just commits.
type forkFixture struct {
	*schedFixture
	merges, others atomic.Int32
}

// newForkFixture builds a forkFixture whose merge ticket n runs merged(n) after its rebase.
func newForkFixture(t *testing.T, merged func(f *forkFixture, n int)) *forkFixture {
	t.Helper()
	return newForkFixtureWith(t, map[string]servertest.TicketOpts{"01": {}}, merged)
}

// newForkFixtureWith is newForkFixture over the epic's tickets opts.
func newForkFixtureWith(t *testing.T, opts map[string]servertest.TicketOpts, merged func(f *forkFixture, n int)) *forkFixture {
	t.Helper()
	ff := &forkFixture{}
	ff.schedFixture = newSchedFixture(t, opts, func(f *schedFixture, p *servertest.Turn, id string) {
		switch {
		case !strings.HasPrefix(p.Address, "proj:"+schedEpic+"/"):
			ff.others.Add(1)
			commitWork(t, p, "other")
		case !isMergeTurn(p):
			commitWork(t, p, id)
			moveMain(t, f.Repo, id)
		default:
			gitOut(t, p.Cwd, "rebase", "-q", "main")
			if n := int(ff.merges.Add(1)); merged != nil {
				merged(ff, n)
			}
			reportIteration(t, f.TicketFile(t, id), "finished")
		}
	})
	return ff
}

func (f *schedFixture) mergeTicketFiles(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(f.Issues, "*-merge.md"))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func (f *schedFixture) rootQueued(t *testing.T) bool {
	t.Helper()
	q, err := f.H.Client.Queue.Items(context.Background())
	if err != nil {
		t.Error(err)
		return false
	}
	return slices.ContainsFunc(q, func(e wire.QueueItem) bool { return e.Address == "proj:"+schedEpic+"/01" })
}

// Large: the merge ticket's finish could fail to merge the rebased epic or release its dependent too early, which needs a real trunk that moved and a real rebase and merge.
func TestMergeFork_NonFFForksAMergeTicketWhoseFinishMergesTheEpic(t *testing.T) {
	t.Parallel()
	f := newForkFixture(t, func(f *forkFixture, _ int) {
		if !f.rootQueued(t) {
			t.Error("root dequeued while its merge ticket runs")
		}
		q, err := f.H.Client.Queue.Items(context.Background())
		if err != nil {
			t.Error(err)
		}
		for _, it := range q {
			if it.EnqueuedAt.IsZero() {
				t.Errorf("%s queued with no enqueue time", it.Address)
			}
		}
		if md := f.EpicMD(t); strings.Contains(md, "completed_at:") || strings.Contains(md, "merged_at:") {
			t.Errorf("epic stamped while its merge ticket runs:\n%s", md)
		}
		if n := f.others.Load(); n != 0 {
			t.Errorf("whole-epic dependent launched %d times before the merge", n)
		}
	})
	servertest.WriteTicketWith(t, f.Store, "proj", "dep", "01", "d", servertest.TicketOpts{})
	servertest.WriteEpicBlockedBy(t, f.Store, "proj", "dep", schedEpic)
	f.H.Server.Rescan()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if res, err := f.H.Client.Queue.Add(ctx, "proj:dep/01", "claude"); err != nil || res.Refused {
		t.Fatalf("add dep: %+v, %v", res, err)
	}
	evs := f.QueueEpic(ctx, t, "01")
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "proj:"+schedEpic)

	if got := f.merges.Load(); got != 1 {
		t.Errorf("merge turns = %d, want 1", got)
	}
	files := f.mergeTicketFiles(t)
	if len(files) != 1 {
		t.Fatalf("merge tickets = %v, want one", files)
	}
	body := servertest.ReadFile(t, files[0])
	if strings.Contains(body, "parent:") || !strings.Contains(body, "type: merge") || !strings.Contains(body, "status: done") {
		t.Errorf("merge ticket is not a done top-level merge ticket:\n%s", body)
	}
	f.AssertStamps(t, true)
	wantAddr := "original_address: proj:" + schedEpic + "/" + strings.TrimSuffix(filepath.Base(files[0]), "-merge.md")
	if !strings.Contains(body, "created_at:") || !strings.Contains(body, wantAddr) {
		t.Errorf("merge ticket lacks created_at or %q:\n%s", wantAddr, body)
	}
	if got := f.Git(t, "rev-parse", "main"); got != f.Git(t, "rev-parse", schedEpic) {
		t.Errorf("main at %s, want the rebased feature branch tip", got)
	}
	if f.rootQueued(t) {
		t.Error("root still queued after the merge")
	}
	waitUntil(t, "the dependent to launch", func() bool { return f.others.Load() > 0 })
}

// Story 17 of the epic-diff spec on the Merge-ticket path: the epic is stacked
// on a blocker whose branch moves on, the Merge ticket rebases onto the new
// tip, and the stamp is that tip before and the epic's tip after.
// Large: the stamped range could miss the blocker's moved tip, which needs a real blocker branch that moves and a real rebase and merge.
func TestMergeFork_StackedEpicStampsTheBlockersTipBeforeAndAfterItsMergeTicket(t *testing.T) {
	t.Parallel()
	var blockerMoved atomic.Value
	f := newSchedFixture(t, map[string]servertest.TicketOpts{"01": {}}, func(f *schedFixture, p *servertest.Turn, id string) {
		if isMergeTurn(p) {
			gitOut(t, p.Cwd, "rebase", "-q", servertest.StackBlocker)
			reportIteration(t, f.TicketFile(t, id), "finished")
			return
		}
		commitWork(t, p, id)
		f.EnableStackedAutoMerge(t)
		tip := strings.TrimSpace(f.Git(t, "rev-parse", servertest.StackBlocker))
		moved := strings.TrimSpace(f.Git(t, "commit-tree", tip+"^{tree}", "-p", tip, "-m", "blocker moves on"))
		f.Git(t, "update-ref", "refs/heads/"+servertest.StackBlocker, moved)
		blockerMoved.Store(moved)
	})
	f.StackOnBlocker(t)

	f.RunEpic(t, wire.EventRootCompleted)

	moved, _ := blockerMoved.Load().(string)
	e := tickets.LoadEpicTicketMD(filepath.Join(f.Store, "proj", schedEpic))
	after := strings.TrimSpace(f.Git(t, "rev-parse", servertest.StackBlocker))
	if len(f.mergeTicketFiles(t)) != 1 || after != strings.TrimSpace(f.Git(t, "rev-parse", schedEpic)) || after == moved {
		t.Fatalf("blocker at %s, want the rebased epic tip, past %s, via one merge ticket", after, moved)
	}
	if e.RangeBase != moved || e.RangeTip != after {
		t.Errorf("range = %q..%q, want %q..%q", e.RangeBase, e.RangeTip, moved, after)
	}
}

// Story 59 of the pr-flow spec: delivery flips to pr while the Merge ticket runs.
// The ticket finishes, but a pr project never merges locally, so the epic is
// completed and left for a PR (Awaiting PR), with no second Merge ticket.
// Large: a switch to PR delivery mid-run could still merge the epic locally, which needs a real trunk and a real merge ticket run.
func TestMergeFork_DeliverySwitchToPRMidRunFinishesTheTicketAndLeavesTheEpicForAPR(t *testing.T) {
	t.Parallel()
	var f *forkFixture
	f = newForkFixture(t, func(_ *forkFixture, _ int) {
		if err := servertest.WriteProjectRepo(f.Store, "proj", f.Repo, `,"auto-ff-merge":true,"delivery":"pr"`); err != nil {
			t.Error(err)
		}
	})
	if err := servertest.WriteProjectRepo(f.Store, "proj", f.Repo, `,"auto-ff-merge":true,"delivery":"merge"`); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "proj:"+schedEpic)

	if got := f.merges.Load(); got != 1 {
		t.Errorf("merge turns = %d, want 1", got)
	}
	if files := f.mergeTicketFiles(t); len(files) != 1 {
		t.Errorf("merge tickets = %v, want only the running one", files)
	}
	f.AssertStamps(t, false)
	if out := f.Git(t, "branch", "--contains", schedEpic, "main"); strings.TrimSpace(out) != "" {
		t.Errorf("main holds the epic's tip after the switch to pr: %s", out)
	}
	if got := f.H.Server.EpicState(queue.RootRef{Project: "proj", Epic: schedEpic}, tickets.LoadEpicAt(filepath.Join(f.Store, "proj", schedEpic))); got != wire.EpicStateAwaitingPR {
		t.Errorf("epic state = %q, want %q", got, wire.EpicStateAwaitingPR)
	}
	if md := f.EpicMD(t); strings.Contains(md, "pr_number:") || strings.Contains(md, "pr_url:") {
		t.Errorf("epic got a PR:\n%s", md)
	}
}

// Large: a PR epic's finish could merge it locally or squash its commits, which needs a real trunk that moves on and real commits.
func TestMergeFork_AnEpicWithAPRKeepsItsCommitsAndTicketLinesWithNoSquashMergeTicketStampOrLocalMerge(t *testing.T) {
	t.Parallel()
	f := newForkFixtureWith(t, map[string]servertest.TicketOpts{"01": {}, "02": {}}, nil)
	if err := epicstamp.StampEpicFields(filepath.Join(f.Store, "proj", schedEpic), map[string]any{"pr_number": 5, "pr_url": "https://github.com/o/r/pull/5"}); err != nil {
		t.Fatal(err)
	}
	f.H.Server.Rescan()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "proj:"+schedEpic)

	if got := strings.Count(f.Git(t, "log", "--format=%B", "main.."+schedEpic), "Ralph-Loop-Ticket:"); got != 2 {
		t.Errorf("ticket lines on the branch = %d, want 2", got)
	}
	if got := strings.TrimSpace(f.Git(t, "rev-list", "--count", "main.."+schedEpic)); got != "2" {
		t.Errorf("commits on the branch = %s, want 2", got)
	}
	if got := strings.TrimSpace(f.Git(t, "for-each-ref", "refs/gx/squashed/")); got != "" {
		t.Errorf("squashed refs = %s, want none", got)
	}
	if files := f.mergeTicketFiles(t); len(files) != 0 {
		t.Errorf("merge tickets = %v, want none: the watcher forks them, not the finish", files)
	}
	f.AssertStamps(t, false)
	// The tickets' own turns move main on; a local merge would put the epic's commits on it.
	if out := f.Git(t, "branch", "--contains", schedEpic, "main"); strings.TrimSpace(out) != "" {
		t.Errorf("main holds the epic's tip after the finish: %s", out)
	}
}

// Large: a PR epic's merge ticket could squash the epic's commits, which needs real commits and a real merge turn.
func TestMergeFork_AnEpicWithAPRKeepsItsCommitsThroughItsMergeTicket(t *testing.T) {
	t.Parallel()
	var turns atomic.Int32
	extra := map[string]servertest.TicketOpts{"03": {Type: "merge", BlockedBy: []string{"01", "02"}}}
	f := newSquashFixture(t, extra, func(f *schedFixture, p *servertest.Turn) {
		turns.Add(1)
		assertAheadOfMain(t, p, "2")
		rebaseAndFinish(t, f.Store, p)
	})
	if err := epicstamp.StampEpicFields(filepath.Join(f.Store, "proj", schedEpic), map[string]any{"pr_number": 5, "pr_url": "https://github.com/o/r/pull/5"}); err != nil {
		t.Fatal(err)
	}
	f.H.Server.Rescan()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "proj:"+schedEpic)

	if got := turns.Load(); got != 1 {
		t.Errorf("merge turns = %d, want 1", got)
	}
}

// Large: a trunk that keeps moving could fork merge tickets without end instead of pausing at the cap, which needs a real trunk that moves between merges.
func TestMergeFork_TrunkMovingTwiceForksAThirdThenPausesAtTheCap(t *testing.T) {
	t.Parallel()
	f := newForkFixture(t, nil)
	// Trunk moves between each merge ticket's finish and its merge: moving it
	// inside the agent's turn would fail the finish check instead.
	var merges atomic.Int32
	f.H.Server.Merger().SetMergeInto(func(repo git.Repo, wts []git.Worktree, branch, target string) (history.MergeOutcome, error) {
		if n := merges.Add(1); n > 1 {
			moveMain(t, f.Repo, fmt.Sprint("land-", n))
		}
		return history.MergeBranchInto(repo, wts, branch, target)
	})

	ev := f.PauseRoot(t)

	if want := "needs rebase: " + schedEpic + " onto main; rebase it, then merge again"; ev.Kind != string(events.NeedsRebase) || ev.Message != want {
		t.Errorf("pause = kind %q, reason %q, want kind %q, reason %q", ev.Kind, ev.Message, events.NeedsRebase, want)
	}
	if got := f.merges.Load(); got != 3 {
		t.Errorf("merge turns = %d, want 3", got)
	}
	files := f.mergeTicketFiles(t)
	if len(files) != 3 {
		t.Fatalf("merge tickets = %v, want three", files)
	}
	for _, path := range files {
		if body := servertest.ReadFile(t, path); !strings.Contains(body, "status: done") {
			t.Errorf("merge ticket not done:\n%s", body)
		}
	}
	f.AssertRootQueued(t)
	f.AssertStamps(t, false)
}

// Large: a dirty trunk after a merge ticket could fork another ticket instead of pausing, which needs a real dirty trunk and a real merge.
func TestMergeFork_DirtyTrunkAfterAMergeTicketPausesWithoutAnother(t *testing.T) {
	t.Parallel()
	f := newForkFixture(t, func(f *forkFixture, _ int) {
		// An untracked file in main's checkout that the merge would overwrite.
		testutil.WriteFile(t, f.Repo, "01.txt", "local")
	})

	ev := f.PauseRoot(t)

	if ev.Kind != string(events.DirtyTrunk) {
		t.Errorf("kind = %q, want %q (%s)", ev.Kind, events.DirtyTrunk, ev.Message)
	}
	time.Sleep(200 * time.Millisecond) // a second merge ticket would follow within a few polls
	files := f.mergeTicketFiles(t)
	if len(files) != 1 {
		t.Fatalf("merge tickets = %v, want one", files)
	}
	if body := servertest.ReadFile(t, files[0]); !strings.Contains(body, "status: done") {
		t.Errorf("merge ticket not done:\n%s", body)
	}
	if got := f.merges.Load(); got != 1 {
		t.Errorf("merge turns = %d, want 1", got)
	}
	f.AssertRootQueued(t)
}
