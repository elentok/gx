package removedflows_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/recovery"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
)

func ctx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return c
}

// startSkipped starts a server with recovery on and no catalog entry, queued
// paused, and leaves ticket 01 of epic-a paused by a failure that a removal
// made recovery skip. ids are the epic's tickets; the removed entry is the last.
func startSkipped(t *testing.T, ids ...string) *servertest.Harness {
	t.Helper()
	store := t.TempDir()
	for _, id := range ids {
		servertest.WriteTicket(t, store, "proj", "epic-a", id, "ticket "+id, "")
	}
	servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
	h := servertest.StartWithStore(t, store, func(c *server.Config) {
		c.Recovery = recovery.Catalog{Enabled: true}
	})
	entry := "proj:epic-a/" + ids[len(ids)-1]
	if _, err := h.Client.Queue.Pause(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if res, err := h.Client.Queue.Add(ctx(t), entry, ""); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	if res, err := h.Client.Queue.Remove(ctx(t), entry); err != nil || res.Refused {
		t.Fatalf("remove: %+v, %v", res, err)
	}
	if err := h.Server.PauseAs("proj:epic-a/01", events.IterationError, "broken"); err != nil {
		t.Fatalf("pause: %v", err)
	}
	servertest.Await(t, func() bool { return count(t, h, events.RecoveryDeferred, "01") > 0 })
	return h
}

func readLog(t *testing.T, h *servertest.Harness) []runlog.Event {
	t.Helper()
	log, _, _ := runlog.ReadEvents(filepath.Join(h.TicketStore, "proj"), "epic-a")
	return log
}

// count is how many events of typ the run log holds for ticket.
func count(t *testing.T, h *servertest.Harness, typ events.Type, ticket string) int {
	t.Helper()
	n := 0
	for _, ev := range readLog(t, h) {
		if events.Type(ev.Type) == typ && ev.Ticket == ticket {
			n++
		}
	}
	return n
}

func investigations(t *testing.T, h *servertest.Harness) (n int, allHaveParent bool) {
	t.Helper()
	allHaveParent = true
	for _, tk := range rigs.EpicTickets(t, h).Tickets {
		if tk.Type == string(schema.TypeInvestigate) {
			n++
			allHaveParent = allHaveParent && tk.Parent != nil
		}
	}
	return n, allHaveParent
}

func awaitInvestigate(t *testing.T, h *servertest.Harness) {
	t.Helper()
	servertest.Await(t, func() bool { n, _ := investigations(t, h); return n > 0 })
	if got := rigs.QueueAddresses(t, h); len(got) < 1 || got[0] != "proj:epic-a/01a" {
		t.Errorf("queue = %v, want 01a first", got)
	}
}

func addEntry(t *testing.T, h *servertest.Harness, addr string) {
	t.Helper()
	if res, err := h.Client.Queue.Add(ctx(t), addr, ""); err != nil || res.Refused {
		t.Fatalf("add %s: %+v, %v", addr, res, err)
	}
}

func TestReplay_QueueingARemovedEpicInvestigatesTheSkippedFailure(t *testing.T) {
	t.Parallel()
	h := startSkipped(t, "01", "02")
	addEntry(t, h, "proj:epic-a/02")
	awaitInvestigate(t, h)
	if got := count(t, h, events.RecoveryApplied, "01"); got != 1 {
		t.Errorf("recovery-applied = %d, want 1", got)
	}
}

func TestReplay_AfterARestartBetweenTheFailureAndTheAdd(t *testing.T) {
	t.Parallel()
	h := startSkipped(t, "01", "02")
	h.Restart(t)
	addEntry(t, h, "proj:epic-a/02")
	awaitInvestigate(t, h)
}

func TestReplay_StopBetweenTheQueueWriteAndTheInvestigation(t *testing.T) {
	t.Parallel()
	h := startSkipped(t, "01", "02")
	h.RestartAfter(t, func() {
		data, err := json.Marshal([]wire.QueueItem{queue.NewItem("proj:epic-a/02", "")})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(h.StateDir, projects.QueueFileName), data, 0o600); err != nil {
			t.Fatal(err)
		}
	})
	servertest.Await(t, func() bool { n, _ := investigations(t, h); return n > 0 })
}

func TestReplay_ASkippedFailureIsInvestigatedOnce(t *testing.T) {
	t.Parallel()
	h := startSkipped(t, "01", "02")
	addEntry(t, h, "proj:epic-a/02")
	awaitInvestigate(t, h)
	if res, err := h.Client.Queue.Remove(ctx(t), "proj:epic-a"); err != nil || res.Refused {
		t.Fatalf("remove: %+v, %v", res, err)
	}
	addEntry(t, h, "proj:epic-a/02")
	// A restart settles the replay of this add and runs the start-up replay too.
	h.Restart(t)
	if n, _ := investigations(t, h); n != 1 {
		t.Errorf("investigate tickets = %d, want 1", n)
	}
	if got := count(t, h, events.RecoveryEscalated, "01"); got != 0 {
		t.Errorf("recovery-escalated = %d, want 0", got)
	}
}

func TestReplay_ATicketNoLongerPausedGetsNoInvestigation(t *testing.T) {
	t.Parallel()
	h := startSkipped(t, "01", "02")
	for _, tk := range rigs.EpicTickets(t, h).Tickets {
		if tk.Identifier == "01" {
			if err := schema.UpdateTicket(tk.Path, func(s *schema.Ticket) { s.Status = schema.StatusOpen }); err != nil {
				t.Fatal(err)
			}
		}
	}
	addEntry(t, h, "proj:epic-a/02")
	servertest.Await(t, func() bool { return count(t, h, events.RecoveryReplayed, "01") > 0 })
	if n, _ := investigations(t, h); n != 0 {
		t.Errorf("investigate tickets = %d, want 0", n)
	}
}

func TestReplay_NoEpicLevelDeadlockWhileAFailureIsPending(t *testing.T) {
	t.Parallel()
	h := startSkipped(t, "01")
	root := queue.RootRef{Project: "proj", Epic: "epic-a"}
	h.Server.Scheduler().CheckDeadlock(root, filepath.Join(h.TicketStore, "proj"), rigs.EpicTickets(t, h))
	for _, ev := range readLog(t, h) {
		if events.Type(ev.Type) == events.Deadlocked {
			t.Fatalf("run log has a deadlocked event: %+v", ev)
		}
	}
}

func TestReplay_WithOnlyThePausedTicketInvestigatesOnceWhenUnpaused(t *testing.T) {
	t.Parallel()
	h := startSkipped(t, "01")
	addEntry(t, h, "proj:epic-a/01")
	if _, err := h.Client.Queue.Resume(ctx(t)); err != nil {
		t.Fatal(err)
	}
	servertest.Await(t, func() bool { n, _ := investigations(t, h); return n > 0 })
	if n, parented := investigations(t, h); n != 1 || !parented {
		t.Errorf("investigate tickets = %d, all with a parent = %v; want 1 and true", n, parented)
	}
}

func TestReplay_ASkippedEpicLevelFailureIsRecordedReplayed(t *testing.T) {
	t.Parallel()
	h := startSkipped(t, "01", "02")
	h.Server.RecoverAsync(recovery.Failure{Address: "proj:epic-a", Type: events.Deadlocked, Kind: events.AllPaused, Reason: "all paused"})
	servertest.Await(t, func() bool { return count(t, h, events.RecoveryDeferred, "") > 0 })
	addEntry(t, h, "proj:epic-a/02")
	servertest.Await(t, func() bool { return count(t, h, events.RecoveryReplayed, "") > 0 })
}
