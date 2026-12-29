package removedflows_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/recovery"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
)

func startUnmatched(t *testing.T) *servertest.Harness {
	t.Helper()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "epic-a", "02", "second", "")
	servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
	return servertest.StartWithStore(t, store, func(c *server.Config) {
		c.Recovery = recovery.Catalog{Enabled: true}
	})
}

func TestRecovery_RemovedEpicFailureStartsNoInvestigationAndLogsDeferred(t *testing.T) {
	t.Parallel()
	h := startUnmatched(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := h.Client.Queue.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	if res, err := h.Client.Queue.Add(ctx, "proj:epic-a/02", ""); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	if res, err := h.Client.Queue.Remove(ctx, "proj:epic-a/02"); err != nil || res.Refused {
		t.Fatalf("remove: %+v, %v", res, err)
	}

	if err := h.Server.PauseAs("proj:epic-a/01", events.IterationError, "broken"); err != nil {
		t.Fatalf("pause: %v", err)
	}
	var deferred, applied int
	servertest.Await(t, func() bool {
		log, _, _ := runlog.ReadEvents(filepath.Join(h.TicketStore, "proj"), "epic-a")
		deferred, applied = 0, 0
		for _, ev := range log {
			switch events.Type(ev.Type) {
			case events.RecoveryDeferred:
				if ev.Ticket == "01" {
					deferred++
				}
			case events.RecoveryApplied:
				applied++
			}
		}
		return deferred > 0
	})
	if deferred != 1 || applied != 0 {
		t.Errorf("deferred = %d, applied = %d; want 1 and 0", deferred, applied)
	}
	for _, tk := range rigs.EpicTickets(t, h).Tickets {
		if tk.Identifier == "01a" {
			t.Errorf("investigate ticket 01a exists")
		}
	}
	if got := rigs.QueueAddresses(t, h); len(got) != 0 {
		t.Errorf("queue = %v, want empty", got)
	}
}

func TestRecovery_InvestigatorRetryOnRemovedEpicIsRefused(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", "epic-a", "01", "first", servertest.TicketOpts{Type: "implement"})
	servertest.WriteTicketWith(t, store, "proj", "epic-a", "02", "probe", servertest.TicketOpts{Type: "investigate", Parent: "01"})
	servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
	h := servertest.StartWithStore(t, store, func(c *server.Config) {
		c.Recovery = recovery.Catalog{Enabled: true}
	})
	starts, _, _ := servertest.RegisterTurn(h)
	if err := h.Server.PauseAs("proj:epic-a/01", events.IterationError, "boom"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// Paused, so the claim loop cannot start an agent between Add and Remove.
	if _, err := h.Client.Queue.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	if res, err := h.Client.Queue.Add(ctx, "proj:epic-a/01", ""); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	if res, err := h.Client.Queue.Remove(ctx, "proj:epic-a"); err != nil || res.Refused {
		t.Fatalf("remove: %+v, %v", res, err)
	}
	servertest.Await(t, func() bool {
		return len(rigs.QueueAddresses(t, h)) == 0 && h.Server.Queue().Removed(queue.RootRef{Project: "proj", Epic: "epic-a"})
	})
	before := len(starts())

	res := servertest.RetryAs(t, h, servertest.InvestigateAddr)
	if !res.Refused || res.Reason != wire.ReasonInvestigateStop {
		t.Errorf("retry = %+v, want an investigate-stop refusal", res)
	}
	if got := len(starts()); got != before {
		t.Errorf("agent starts = %d, want %d", got, before)
	}
}
