package queue_test

import (
	"testing"

	"github.com/elentok/gx/server/queue"
)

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
