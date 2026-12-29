package queue_test

import (
	"context"
	"errors"
	"testing"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
)

// removedEpicA is a paused harness queue whose epic-a a Person removed.
func removedEpicA(t *testing.T) *queue.Queue {
	t.Helper()
	h, _ := startPausedTwoRoots(t)
	if res, err := h.Client.Queue.Remove(context.Background(), "proj:epic-a"); err != nil || res.Refused {
		t.Fatalf("remove = %+v, %v", res, err)
	}
	if !h.Server.Queue().Removed(epicA) {
		t.Fatal("epic-a is not removed")
	}
	return h.Server.Queue()
}

func TestRequeueRemoved_WaitsForTheReadyEpicAllocationLock(t *testing.T) {
	t.Parallel()
	h, epicPath := startPausedReadyEpic(t)
	q := h.Server.Queue()
	if res, err := queue.AddFront(q, readyRoot); err != nil || res.Refused {
		t.Fatalf("add = %+v, %v", res, err)
	}
	if res, err := h.Client.Queue.Remove(t.Context(), readyRoot.String()); err != nil || res.Refused {
		t.Fatalf("remove = %+v, %v", res, err)
	}
	holdAllocations(t, epicPath)
	if res, err := queue.RequeueRemoved(q, readyRoot); err == nil {
		t.Errorf("RequeueRemoved = %+v, want a lock error", res)
	}
	if items := q.List(); len(items) != 0 || !q.Removed(readyRoot) {
		t.Errorf("queue = %v, removed = %v; want it unchanged", items, q.Removed(readyRoot))
	}
}

func TestRequeueAround_SuccessRequeuesTheRemovedRootAfterAct(t *testing.T) {
	t.Parallel()
	q := removedEpicA(t)
	ran := false
	res, err := queue.RequeueAround(q, epicA, true, func() (wire.QueueResult, error) {
		ran = true
		if len(q.List()) != 0 {
			t.Errorf("queue = %v during act; want it still empty", q.List())
		}
		return wire.QueueResult{Outcome: wire.OutcomeQueued}, nil
	})
	if err != nil || res.Refused || res.Outcome != wire.OutcomeQueued || !ran {
		t.Fatalf("res = %+v, err = %v, ran = %v", res, err, ran)
	}
	if q.Removed(epicA) || len(q.List()) != 1 {
		t.Errorf("removed = %v, queue = %v; want epic-a queued again", q.Removed(epicA), q.List())
	}
}

func TestRequeueAround_RefusedOrFailedActRequeuesNothing(t *testing.T) {
	t.Parallel()
	q := removedEpicA(t)
	res, err := queue.RequeueAround(q, epicA, true, func() (wire.QueueResult, error) {
		return queue.Refusal(wire.ReasonNotPaused, "no"), nil
	})
	if err != nil || !res.Refused {
		t.Fatalf("res = %+v, err = %v; want the act refusal back", res, err)
	}
	boom := errors.New("boom")
	if _, err := queue.RequeueAround(q, epicA, true, func() (wire.QueueResult, error) { return wire.QueueResult{}, boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v; want boom", err)
	}
	if !q.Removed(epicA) || len(q.List()) != 0 {
		t.Errorf("removed = %v, queue = %v; want the root still removed", q.Removed(epicA), q.List())
	}
}

func TestRequeueAround_NotAPersonRunsActAlone(t *testing.T) {
	t.Parallel()
	q := removedEpicA(t)
	ran := false
	if _, err := queue.RequeueAround(q, epicA, false, func() (wire.QueueResult, error) { ran = true; return wire.QueueResult{}, nil }); err != nil || !ran {
		t.Fatalf("ran = %v, err = %v", ran, err)
	}
	if !q.Removed(epicA) {
		t.Error("a non-Person act requeued the root")
	}
}
