package queue_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
)

func addresses(items []wire.QueueItem) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Address
	}
	return out
}

func startReplaceHarness(t *testing.T) *servertest.Harness {
	t.Helper()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "root", "")
	servertest.WriteTicket(t, store, "other", "epic-b", "01", "solo", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	child := "---\nid: \"02\"\nstatus: open\ntype: implement\nparent: \"01\"\n---\n\n# child\n"
	if err := os.WriteFile(filepath.Join(store, "proj", "epic-a", "issues", "02-child.md"), []byte(child), 0o644); err != nil {
		t.Fatal(err)
	}
	h := servertest.StartWithStore(t, store, func(c *server.Config) {
		c.PollInterval = 50 * time.Millisecond
	})
	servertest.RegisterTurn(h)
	return h
}

func TestQueueReplace_SwapsOnlyOneProjectsEntries(t *testing.T) {
	t.Parallel()
	h := startReplaceHarness(t)
	ctx := context.Background()
	if _, err := h.Client.Queue.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"proj:epic-a/01", "other:epic-b/01", "proj:epic-a/02"} {
		if res, err := h.Client.Queue.Add(ctx, a, ""); err != nil || res.Refused {
			t.Fatalf("add %s: %+v, %v", a, res, err)
		}
	}

	res, err := h.Client.Queue.Replace(ctx, "proj", []wire.QueueItem{{Address: "proj:epic-a/02", Agent: "codex"}})
	if err != nil || res.Refused {
		t.Fatalf("replace: %+v, %v", res, err)
	}
	got := addresses(res.Queue)
	if len(got) != 2 || got[0] != "other:epic-b/01" || got[1] != "proj:epic-a/02" || res.Queue[1].Agent != "codex" {
		t.Fatalf("queue = %+v, want other kept and proj swapped", res.Queue)
	}

	res, err = h.Client.Queue.Replace(ctx, "proj", []wire.QueueItem{{Address: "proj:epic-a/01"}})
	if err != nil || res.Refused || res.Queue[len(res.Queue)-1].Agent != "" {
		t.Fatalf("replace with no agent = %+v, %v; want an empty agent", res, err)
	}

	res, err = h.Client.Queue.Replace(ctx, "proj", []wire.QueueItem{{Address: "other:epic-b/01"}})
	if err != nil || !res.Refused || res.Reason != wire.ReasonInvalidAddress {
		t.Fatalf("replace with a foreign ticket = %+v, %v", res, err)
	}
}

func TestQueueRemove_CascadesToDescendants(t *testing.T) {
	t.Parallel()
	h := startReplaceHarness(t)
	ctx := context.Background()
	if _, err := h.Client.Queue.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	for _, a := range []string{"proj:epic-a/01", "other:epic-b/01", "proj:epic-a/02"} {
		if res, err := h.Client.Queue.Add(ctx, a, ""); err != nil || res.Refused {
			t.Fatalf("add %s: %+v, %v", a, res, err)
		}
	}
	res, err := h.Client.Queue.Remove(ctx, "proj:epic-a/01")
	if err != nil || res.Refused {
		t.Fatalf("remove: %+v, %v", res, err)
	}
	if got := addresses(res.Queue); len(got) != 1 || got[0] != "other:epic-b/01" {
		t.Fatalf("queue = %v, want only other:epic-b/01", got)
	}
}

// startTwoRootsHarness is startReplaceHarness plus a second root ticket, 03, in
// epic-a, so an entry can be removed while another of the epic stays.
func startTwoRootsHarness(t *testing.T) *servertest.Harness {
	t.Helper()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "root", "")
	servertest.WriteTicket(t, store, "proj", "epic-a", "03", "second", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, func(c *server.Config) {
		c.PollInterval = 50 * time.Millisecond
	})
	servertest.RegisterTurn(h)
	return h
}

// holdTurns keeps every started run live until the test ends, so a run cannot
// settle between expectRun and the verb under test.
func holdTurns(t *testing.T, h *servertest.Harness) {
	t.Helper()
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })
	h.OnTurn(func(*servertest.Turn) { <-done })
}

func TestQueue_ReplaceAndRemoveRefuseWhileAnIterationIsLiveAndTheEpicStays(t *testing.T) {
	t.Parallel()
	h := startTwoRootsHarness(t)
	holdTurns(t, h)
	ctx := context.Background()
	for _, a := range []string{"proj:epic-a/01", "proj:epic-a/03"} {
		if res, err := h.Client.Queue.Add(ctx, a, ""); err != nil || res.Refused {
			t.Fatalf("add %s: %+v, %v", a, res, err)
		}
	}
	servertest.WaitFor(t, 10*time.Second, "a run to start", func() bool { return len(h.Server.Runs()) >= 1 })
	// The scheduler may start either entry; the other one is what stays.
	live, other := h.Server.Runs()[0].Address, "proj:epic-a/03"
	if live == other {
		other = "proj:epic-a/01"
	}

	res, err := h.Client.Queue.Remove(ctx, live)
	if err != nil || !res.Refused || res.Reason != wire.ReasonTicketLive {
		t.Fatalf("remove = %+v, %v", res, err)
	}
	res, err = h.Client.Queue.Replace(ctx, "proj", []wire.QueueItem{{Address: other}})
	if err != nil || !res.Refused || res.Reason != wire.ReasonTicketLive {
		t.Fatalf("replace = %+v, %v", res, err)
	}
	if got := addresses(mustItems(t, h)); len(got) != 2 {
		t.Fatalf("queue = %v, want it untouched", got)
	}
}

func TestQueue_ReplaceAndRemoveAcceptWhileAnIterationIsLiveWhenTheEpicGoes(t *testing.T) {
	t.Parallel()
	for name, drop := range map[string]func(*servertest.Harness) (wire.QueueResult, error){
		"remove the only entry": func(h *servertest.Harness) (wire.QueueResult, error) {
			return h.Client.Queue.Remove(context.Background(), "proj:epic-a/01")
		},
		"remove the epic": func(h *servertest.Harness) (wire.QueueResult, error) {
			return h.Client.Queue.Remove(context.Background(), "proj:epic-a")
		},
		"replace with nothing": func(h *servertest.Harness) (wire.QueueResult, error) {
			return h.Client.Queue.Replace(context.Background(), "proj", nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := startReplaceHarness(t)
			holdTurns(t, h)
			if res, err := h.Client.Queue.Add(context.Background(), "proj:epic-a/01", ""); err != nil || res.Refused {
				t.Fatalf("add: %+v, %v", res, err)
			}
			expectRun(t, h)
			res, err := drop(h)
			if err != nil || res.Refused {
				t.Fatalf("drop = %+v, %v; want accepted", res, err)
			}
			if got := addresses(mustItems(t, h)); len(got) != 0 {
				t.Fatalf("queue = %v, want empty", got)
			}
			if !h.Server.Queue().Removed(queue.RootRef{Project: "proj", Epic: "epic-a"}) {
				t.Fatal("epic-a is not removed")
			}
		})
	}
}

func mustItems(t *testing.T, h *servertest.Harness) []wire.QueueItem {
	t.Helper()
	items, err := h.Client.Queue.Items(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return items
}
