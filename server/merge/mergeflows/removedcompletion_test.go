package mergeflows_test

import (
	"context"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/merge"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
)

// A completion reads the epic before it waits for the trunk, so work queued
// meanwhile must survive its dequeue.
func TestRemovedEpic_CompletionKeepsWorkQueuedWhileItWaited(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.CommitOnBranch(t, repo, "blocker")
	servertest.WriteCompleteEpic(t, store, "blocker")
	servertest.SetProjectRepoNoAutoMerge(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.PollInterval = 50 * time.Millisecond })
	ctx := context.Background()
	if _, err := h.Client.Queue.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	release, err := h.Server.Merger().HoldTrunkLock("proj", "main")
	if err != nil {
		t.Fatal(err)
	}
	queue := func(do func(context.Context, string) (wire.QueueResult, error), address string) {
		t.Helper()
		if res, err := do(ctx, address); err != nil || res.Refused {
			t.Fatalf("%s: %+v, %v", address, res, err)
		}
	}
	add := func(c context.Context, a string) (wire.QueueResult, error) { return h.Client.Queue.Add(c, a, "claude") }
	queue(add, "proj:blocker/01")
	queue(h.Client.Queue.Remove, "proj:blocker/01")
	done := make(chan error, 1)
	go func() { done <- h.Server.Merger().CompleteRootOf("proj:blocker/01") }()
	testutil.WaitFor(t, 30*time.Second, "the completion to reach the trunk lock", func() bool {
		return merge.MergingRoot(h.Server.Merger(), "proj:blocker")
	})

	servertest.WriteTicketWith(t, store, "proj", "blocker", "02", "later", servertest.TicketOpts{})
	h.Server.Rescan()
	queue(add, "proj:blocker/02")
	release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	items, err := h.Client.Queue.Items(ctx)
	if err != nil || len(items) != 1 || items[0].Address != "proj:blocker/02" {
		t.Errorf("queue = %+v, %v; want the new ticket", items, err)
	}
}
