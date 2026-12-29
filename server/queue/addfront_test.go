package queue_test

import (
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/ticketmove"
)

var readyRoot = queue.RootRef{Project: "proj", Epic: readyEpic}

// startPausedReadyEpic is a paused harness with an open Ready epic, and that
// epic's folder.
func startPausedReadyEpic(t *testing.T) (*servertest.Harness, string) {
	t.Helper()
	var project string
	h, _ := rigs.StartEpicDetail(t, func(store string) {
		project = filepath.Join(store, "proj")
		// The server knows a project only once it holds an epic of its own.
		rigs.WriteEpicFiles(t, store, "other", queuedAtLoop, map[string]string{queuedAtOpenMD: rigs.IssueMD("01", "open", "", "A")})
		_, unlock, err := readyepic.OpenEpic(t.TempDir(), project, "proj")
		if err != nil {
			t.Fatal(err)
		}
		unlock()
	})
	if _, err := h.Client.Queue.Pause(t.Context()); err != nil {
		t.Fatal(err)
	}
	return h, filepath.Join(project, readyEpic)
}

// holdAllocations holds the allocation lock a publish into the epic takes.
func holdAllocations(t *testing.T, epicPath string) {
	t.Helper()
	unlock, err := ticketmove.LockEpicAllocations(epicPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unlock)
}

func TestAddFront_WaitsForTheReadyEpicAllocationLock(t *testing.T) {
	t.Parallel()
	h, epicPath := startPausedReadyEpic(t)
	holdAllocations(t, epicPath)
	q := h.Server.Queue()
	if res, err := queue.AddFront(q, readyRoot); err == nil {
		t.Errorf("AddFront = %+v, want a lock error", res)
	}
	if items := q.List(); len(items) != 0 {
		t.Errorf("queue = %v, want it unchanged", items)
	}
}

func TestAddFront_PutsARemovedRootFirstAndClearsItsMark(t *testing.T) {
	t.Parallel()
	q := removedEpicA(t)
	epicB := queue.RootRef{Project: "proj", Epic: "epic-b"}
	if res, err := queue.AddFront(q, epicB); err != nil || res.Refused {
		t.Fatalf("add b = %+v, %v", res, err)
	}
	if res, err := queue.AddFront(q, epicA); err != nil || res.Refused {
		t.Fatalf("add a = %+v, %v", res, err)
	}
	items := q.List()
	if len(items) != 2 || items[0].Address != epicA.String() || items[1].Address != epicB.String() {
		t.Errorf("queue = %v, want epic-a first", items)
	}
	if q.Removed(epicA) {
		t.Error("the removed mark stayed")
	}
}
