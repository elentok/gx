package prflow_test

import (
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/merge"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/tickets"
)

// removeEpic queues epic-a, then takes it off the queue as a Person does.
func removeEpic(t *testing.T, f *rigs.PRFlow) {
	t.Helper()
	if res, err := f.H.Client.Queue.Add(t.Context(), "proj:epic-a/01", "claude"); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	if res, err := f.H.Client.Queue.Remove(t.Context(), "proj:epic-a/01"); err != nil || res.Refused {
		t.Fatalf("remove: %+v, %v", res, err)
	}
	servertest.Await(t, func() bool { return f.H.Server.Queue().Removed(epicRoot) })
}

func queueAgain(t *testing.T, f *rigs.PRFlow) {
	t.Helper()
	if res, err := f.H.Client.Queue.Add(t.Context(), "proj:epic-a/01", "claude"); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
}

func TestRemoved_AutoPROpensOnlyOnceQueuedAgain(t *testing.T) {
	// Removed before auto-pr is on, so the background poll cannot start a text first.
	f := openRig(t, "")
	removeEpic(t, f)
	setProject(t, f, autoOn)
	f.Tick(t)
	if n := len(prTextTickets(f)); n != 0 {
		t.Fatalf("pr-text tickets = %d while removed", n)
	}
	queueAgain(t, f)
	f.Tick(t)
	if n := len(prTextTickets(f)); n != 1 {
		t.Errorf("pr-text tickets = %d after queueing again, want 1", n)
	}
}

func TestRemoved_AFinishedTextStillOpensTheDraft(t *testing.T) {
	f := openRig(t, goodText)
	removeEpic(t, f)
	f.Tick(t)
	if creates(f) != 1 {
		t.Errorf("pr create calls = %d, want 1", creates(f))
	}
}

func TestRemoved_FailedCheckStartsNoRerunAndNoCIFix(t *testing.T) {
	for name, withRerun := range map[string]bool{"after a rerun": true, "before a rerun": false} {
		t.Run(name, func(t *testing.T) {
			f := rigs.StartPRFlow(t, rigs.PRFlowOpts{Paused: true})
			failingPR(t, f, "sha1", done("build", "FAILURE", 11))
			if withRerun {
				reran(t, f, "sha1", "11/build")
			}
			removeEpic(t, f)
			f.Tick(t)
			f.Tick(t)
			if n := len(ciFixTickets(f)); n != 0 {
				t.Errorf("ci-fix tickets = %d while removed", n)
			}
			if n := len(rerunCalls(f)); n != 0 {
				t.Errorf("job reruns = %d while removed", n)
			}
			if got := kinds(t, f); len(got) != boolInt(withRerun) {
				t.Errorf("activity = %v while removed", got)
			}
			if q, err := f.H.Client.Queue.Items(t.Context()); err != nil || len(q) != 0 {
				t.Errorf("queue = %+v, %v, want empty", q, err)
			}
		})
	}
}

func TestRemoved_CIFixForksOnceQueuedAgain(t *testing.T) {
	f := rigs.StartPRFlow(t, rigs.PRFlowOpts{Paused: true})
	failingPR(t, f, "sha1", done("build", "FAILURE", 11))
	reran(t, f, "sha1", "11/build")
	removeEpic(t, f)
	f.Tick(t)
	queueAgain(t, f)
	f.Tick(t)
	if n := len(ciFixTickets(f)); n != 1 {
		t.Errorf("ci-fix tickets = %d after queueing again, want 1", n)
	}
}

func TestRemoved_ConflictForksNoMergeTicketUntilQueuedAgain(t *testing.T) {
	f := rigs.StartPRFlow(t, rigs.PRFlowOpts{Paused: true})
	f.PRBranch(t, "epic.txt")
	f.ConflictingPR(t, "CONFLICTING")
	removeEpic(t, f)
	f.Tick(t)
	f.Tick(t)
	if n := len(f.MergeTickets()); n != 0 {
		t.Fatalf("merge tickets = %d while removed", n)
	}
	queueAgain(t, f)
	f.Tick(t)
	if n := len(f.MergeTickets()); n != 1 {
		t.Errorf("merge tickets = %d after queueing again, want 1", n)
	}
}

func TestRemoved_MergedPRIsStillRecorded(t *testing.T) {
	f, _ := mergedRig(t)
	removeEpic(t, f)
	f.Tick(t)
	if e := tickets.LoadEpicAt(f.EpicDir()); e.MergedAt.IsZero() {
		t.Error("merged_at not stamped for a removed epic")
	}
}

func TestRemoved_MergeClearsTheRemovedMark(t *testing.T) {
	f := openRig(t, goodText)
	if err := servertest.WriteProjectRepo(f.Store, "proj", f.Origin.Local, `,"auto-ff-merge":true`); err != nil {
		t.Fatal(err)
	}
	f.Rescan(t)
	removeEpic(t, f)
	if !f.H.Server.Queue().Removed(epicRoot) {
		t.Fatal("epic is not removed before the merge")
	}
	if res, err := f.H.Client.Tickets.EpicMerge(t.Context(), "proj:epic-a"); err != nil || res.Refused {
		t.Fatalf("merge = %+v, %v", res, err)
	}
	if f.H.Server.Queue().Removed(epicRoot) {
		t.Error("epic is still removed after Merge")
	}
}

// A completion loads the epic before it waits for the trunk, so it must not
// dequeue the text ticket Create PR queued meanwhile.
func TestRemoved_AStaleCompletionKeepsAnEpicCreatePRQueuedAgain(t *testing.T) {
	f := writingRig(t)
	release, err := f.H.Server.Merger().HoldTrunkLock("proj", "main")
	if err != nil {
		t.Fatal(err)
	}
	removeEpic(t, f)
	done := make(chan error, 1)
	go func() { done <- f.H.Server.Merger().CompleteRootOf("proj:epic-a/01") }()
	servertest.Await(t, func() bool { return merge.MergingRoot(f.H.Server.Merger(), "proj:epic-a") })

	createPR(t, f)
	release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	// The claim loop's poll may have started a completion of its own.
	if !f.H.Server.WaitSettled(15 * time.Second) {
		t.Fatal("a completion never ended")
	}

	if got, want := queuedAddresses(t, f), []string{"proj:epic-a", "proj:epic-b"}; !slices.Equal(got, want) {
		t.Errorf("queue = %v, want %v", got, want)
	}
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
