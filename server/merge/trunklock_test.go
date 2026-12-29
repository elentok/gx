package merge_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/epicstamp"
)

// Large: two epics could both merge or pause as merge-failed, which needs two real epics racing for one trunk.
func TestTrunkLock_TwoEpicsFinishingTogetherMergeOneAndPauseTheOtherAsNonFF(t *testing.T) {
	t.Parallel()
	const other = "other"
	f := newSchedFixture(t, atMergeCap(map[string]servertest.TicketOpts{"01": {}}), func(_ *schedFixture, p *servertest.Turn, id string) {
		epic, _, _ := strings.Cut(strings.TrimPrefix(p.Address, "proj:"), "/")
		commitWork(t, p, epic+"-"+id)
	})
	for id, opts := range atMergeCap(map[string]servertest.TicketOpts{"01": {}}) {
		servertest.WriteTicketWith(t, f.Store, "proj", other, id, "t", opts)
	}
	f.H.Server.Rescan()
	var inFlight, overlapped atomic.Int32
	f.H.Server.Merger().SetMergeInto(func(repo git.Repo, wts []git.Worktree, branch, target string) (history.MergeOutcome, error) {
		if inFlight.Add(1) > 1 {
			overlapped.Add(1)
		}
		defer inFlight.Add(-1)
		// Negative wait: hold the merge long enough for the other epic to try its own meanwhile.
		time.Sleep(500 * time.Millisecond)
		return history.MergeBranchInto(repo, wts, branch, target)
	})

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	if res, err := f.H.Client.Queue.Add(ctx, "proj:"+other+"/01", "claude"); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	var completed, paused []wire.Event
	for len(completed)+len(paused) < 2 {
		select {
		case ev := <-evs:
			switch ev.Type {
			case wire.EventIterationFailed:
				t.Fatalf("iteration-failed: %+v", ev)
			case wire.EventRootCompleted:
				completed = append(completed, ev)
			case wire.EventRootPaused:
				paused = append(paused, ev)
			}
		case <-ctx.Done():
			t.Fatalf("roots did not settle: completed %+v, paused %+v", completed, paused)
		}
	}

	if overlapped.Load() > 0 {
		t.Error("two merges into main ran at once")
	}
	if len(completed) != 1 || len(paused) != 1 {
		t.Fatalf("completed %+v, paused %+v, want one each", completed, paused)
	}
	if p := paused[0]; p.Kind != "needs-rebase" || !strings.HasPrefix(p.Message, "needs rebase: ") {
		t.Errorf("pause = kind %q, reason %q, want a needs-rebase pause", p.Kind, p.Message)
	}
	merged := strings.TrimPrefix(completed[0].Address, "proj:")
	if got := f.Git(t, "rev-parse", "main"); got != f.Git(t, "rev-parse", merged) {
		t.Errorf("main at %s, want %s's tip", got, merged)
	}
}

// Large: an epic marked merged by hand mid-run could be merged again or notify twice, which needs the whole scheduler run.
func TestTrunkLock_AlreadyMergedEpicDoesNoGitWorkAndNotifiesOnce(t *testing.T) {
	t.Parallel()
	chat, count := chatRecorder(t)
	f := newSchedFixture(t, map[string]servertest.TicketOpts{"01": {}}, func(f *schedFixture, p *servertest.Turn, id string) {
		commitWork(t, p, id)
		// A person merged the epic while its last ticket ran.
		if err := epicstamp.StampEpicFields(filepath.Join(f.Store, "proj", schedEpic), map[string]any{"merged_at": time.Now().UTC()}); err != nil {
			t.Error(err)
		}
	}, chat)
	f.H.Server.Merger().SetMergeInto(func(git.Repo, []git.Worktree, string, string) (history.MergeOutcome, error) {
		t.Error("merge core called for an already merged epic")
		return history.MergeOutcome{}, errors.New("unexpected")
	})
	main := f.Git(t, "rev-parse", "main")

	f.runEpic(t, wire.EventRootCompleted)

	if got := f.Git(t, "rev-parse", "main"); got != main {
		t.Errorf("main moved to %s", got)
	}
	q, err := f.H.Client.Queue.Items(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(q) != 0 {
		t.Errorf("queue = %+v, want the root dequeued", q)
	}
	if got := waitForChat(count, epicMergedText); got != 1 {
		t.Errorf("%q sent %d times, want once", epicMergedText, got)
	}
	f.AssertStamps(t, true)
}

// Large: a trunk that moved could pause as merge-failed, which needs a real trunk commit between check and merge.
func TestTrunkLock_TrunkMovedBeforeTheFFPausesNeedsRebaseNotMergeFailed(t *testing.T) {
	t.Parallel()
	f := newSchedFixture(t, atMergeCap(map[string]servertest.TicketOpts{"01": {}}), func(_ *schedFixture, p *servertest.Turn, id string) {
		commitWork(t, p, id)
	})
	f.H.Server.Merger().SetMergeInto(func(git.Repo, []git.Worktree, string, string) (history.MergeOutcome, error) {
		// Git's ff check passed, then trunk moved and the ff itself failed.
		testutil.WriteFile(t, f.Repo, "moved.txt", "moved")
		testutil.CommitAll(t, f.Repo, "main moves on")
		return history.MergeOutcome{}, errors.New("cannot lock ref 'refs/heads/main'")
	})

	ev := f.PauseRoot(t)

	if ev.Kind != "needs-rebase" || ev.Message != "needs rebase: "+schedEpic+" onto main; rebase it, then merge again" {
		t.Errorf("pause = kind %q, reason %q, want a needs-rebase pause", ev.Kind, ev.Message)
	}
	f.AssertRootQueued(t)
	f.AssertStamps(t, false)
}
