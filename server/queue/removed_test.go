package queue_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
)

var epicA = queue.RootRef{Project: "proj", Epic: "epic-a"}

// startPausedTwoRoots returns a paused harness with 01 and 03 of epic-a queued, and the store path.
func startPausedTwoRoots(t *testing.T) (*servertest.Harness, string) {
	t.Helper()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "root", "")
	servertest.WriteTicket(t, store, "proj", "epic-a", "03", "second", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.PollInterval = 50 * time.Millisecond })
	servertest.RegisterTurn(h)
	ctx := context.Background()
	if _, err := h.Client.Queue.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"proj:epic-a/01", "proj:epic-a/03"} {
		if res, err := h.Client.Queue.Add(ctx, a, ""); err != nil || res.Refused {
			t.Fatalf("add %s: %+v, %v", a, res, err)
		}
	}
	return h, store
}

func TestQueueRemove_EpicAddressDropsEveryTicketEntry(t *testing.T) {
	t.Parallel()
	h, _ := startPausedTwoRoots(t)
	ctx := context.Background()
	res, err := h.Client.Queue.Remove(ctx, "proj:epic-a")
	if err != nil || res.Refused || len(res.Queue) != 0 {
		t.Fatalf("remove epic = %+v, %v; want accepted and empty", res, err)
	}
	if !h.Server.Queue().Removed(epicA) {
		t.Fatal("epic-a is not removed")
	}
	res, err = h.Client.Queue.Remove(ctx, "proj:epic-a")
	if err != nil || !res.Refused || res.Reason != wire.ReasonNotQueued {
		t.Fatalf("second remove = %+v, %v; want not queued", res, err)
	}
}

func TestQueueRemove_EpicIsRemovedAfterTheLastTicketEntryOnly(t *testing.T) {
	t.Parallel()
	h, _ := startPausedTwoRoots(t)
	ctx := context.Background()
	if res, err := h.Client.Queue.Remove(ctx, "proj:epic-a/01"); err != nil || res.Refused {
		t.Fatalf("remove 01: %+v, %v", res, err)
	}
	if h.Server.Queue().Removed(epicA) {
		t.Fatal("epic-a removed while 03 is queued")
	}
	if res, err := h.Client.Queue.Remove(ctx, "proj:epic-a/03"); err != nil || res.Refused {
		t.Fatalf("remove 03: %+v, %v", res, err)
	}
	if got := h.Server.Queue().RemovedRoots(); len(got) != 1 || got[0] != epicA {
		t.Fatalf("removed roots = %v, want [epic-a]", got)
	}
}

func TestQueueReplace_DroppingEveryEntryRemovesTheEpicButKeepingOneDoesNot(t *testing.T) {
	t.Parallel()
	h, _ := startPausedTwoRoots(t)
	ctx := context.Background()
	if res, err := h.Client.Queue.Replace(ctx, "proj", []wire.QueueItem{{Address: "proj:epic-a/03"}}); err != nil || res.Refused {
		t.Fatalf("replace keeping one: %+v, %v", res, err)
	}
	if h.Server.Queue().Removed(epicA) {
		t.Fatal("epic-a removed though 03 stays")
	}
	if res, err := h.Client.Queue.Replace(ctx, "proj", nil); err != nil || res.Refused {
		t.Fatalf("replace with nothing: %+v, %v", res, err)
	}
	if !h.Server.Queue().Removed(epicA) {
		t.Fatal("epic-a is not removed")
	}
}

func TestQueueRemoved_SurvivesRestartAndEndsOnAddAndMerge(t *testing.T) {
	t.Parallel()
	h, store := startPausedTwoRoots(t)
	ctx := context.Background()
	if res, err := h.Client.Queue.Remove(ctx, "proj:epic-a"); err != nil || res.Refused {
		t.Fatalf("remove: %+v, %v", res, err)
	}
	h.Restart(t)
	servertest.RegisterTurn(h)
	if !h.Server.Queue().Removed(epicA) {
		t.Fatal("mark lost over a restart")
	}

	if res, err := h.Client.Queue.Add(ctx, "proj:epic-a/01", ""); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	if h.Server.Queue().Removed(epicA) {
		t.Fatal("mark kept after an add")
	}

	if res, err := h.Client.Queue.Remove(ctx, "proj:epic-a"); err != nil || res.Refused {
		t.Fatalf("remove again: %+v, %v", res, err)
	}
	h.Server.Merger().StampEpic(epicA, filepath.Join(store, "proj", "epic-a"), "merged_at")
	if h.Server.Queue().Removed(epicA) {
		t.Fatal("mark kept after a merge")
	}
}

func TestQueueRemoved_NotSetByGxsOwnRemovalOrForANeverQueuedEpic(t *testing.T) {
	t.Parallel()
	h, _ := startPausedTwoRoots(t)
	if _, err := h.Server.Queue().RemoveRoot(epicA); err != nil {
		t.Fatal(err)
	}
	if h.Server.Queue().Removed(epicA) {
		t.Fatal("gx's own removal set the mark")
	}
	if h.Server.Queue().Removed(queue.RootRef{Project: "other", Epic: "never"}) {
		t.Fatal("a never queued epic is removed")
	}
}

func TestQueueAddUnlessRemoved_RefusesARemovedRootAndLeavesTheMark(t *testing.T) {
	t.Parallel()
	h, _ := startPausedTwoRoots(t)
	ctx := context.Background()
	if res, err := h.Client.Queue.Remove(ctx, "proj:epic-a"); err != nil || res.Refused {
		t.Fatalf("remove = %+v, %v", res, err)
	}
	res, err := queue.AddUnlessRemoved(h.Server.Queue(), wire.QueueRequest{Address: "proj:epic-a/01", Front: true})
	if err != nil || !res.Refused || res.Reason != wire.ReasonEpicRemoved {
		t.Fatalf("add = %+v, %v; want an epic-removed refusal", res, err)
	}
	if !h.Server.Queue().Removed(epicA) || len(h.Server.Queue().List()) != 0 {
		t.Errorf("removed = %v, queue = %v; want the mark kept and the queue empty", h.Server.Queue().Removed(epicA), h.Server.Queue().List())
	}
}
