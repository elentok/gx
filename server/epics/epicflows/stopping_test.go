package epicflows_test

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
)

// Seam: an epic removed while a ticket of it still runs is stopping, on its card
// and its detail, never ready to queue; queued again it is neither. No path
// deletes the run while an Agent waits on a question, so the run keeps it so.
func TestEpic_RemovedWithARunningTicketIsStoppingUntilQueuedAgain(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	rigs.WriteProjectEpic(t, store, "proj", "work", "---\nstatus: open\n---\n", map[string]string{
		"01-a.md": rigs.IssueMD("01", "claimed", "", "A"),
		"02-b.md": rigs.IssueMD("02", "open", "", "B"),
	})
	rigs.WriteProjectEpic(t, store, "proj", "idle", "---\nstatus: open\n---\n", map[string]string{
		"01-a.md": rigs.IssueMD("01", "open", "", "A"),
	})
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	servertest.RegisterTurn(h)
	h.Server.Registry().PutRunAt("proj:work", runs.Run{Address: "proj:work/01", Runner: "pty"}, time.Now())
	ctx := t.Context()
	hs, err := h.Client.Handshake(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cardOf := func(name string) wire.EpicListRow {
		code, body := servertest.WebDo(t, h, http.MethodGet, hs.WebURL+"/v1/epics")
		for _, r := range rigs.GetEpicList(t, code, body).Epics {
			if r.Name == name {
				return r
			}
		}
		t.Fatalf("no %s card", name)
		return wire.EpicListRow{}
	}
	card := func() wire.EpicListRow { return cardOf("work") }
	offersQueue := func(r wire.EpicListRow) bool {
		return slices.ContainsFunc(r.Actions, func(a wire.CardAction) bool { return a.Kind == wire.CardActionQueue })
	}
	if r := cardOf("idle"); r.State != wire.EpicListReady || !offersQueue(r) {
		t.Errorf("ready card = state %q actions %+v, want ready with Queue", r.State, r.Actions)
	}
	if res, err := h.Client.Queue.Add(ctx, "proj:work", ""); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	if r := card(); len(r.Stopping) != 0 {
		t.Fatalf("queued epic stopping = %+v, want none", r.Stopping)
	}

	if res, err := h.Client.Queue.Remove(ctx, "proj:work"); err != nil || res.Refused {
		t.Fatalf("remove: %+v, %v", res, err)
	}
	r := card()
	if len(r.Stopping) != 1 || r.Stopping[0].Address != "proj:work/01" || r.State == wire.EpicListReady {
		t.Errorf("removed card = state %q stopping %+v, want ticket 01 stopping and not ready", r.State, r.Stopping)
	}
	if offersQueue(r) {
		t.Errorf("stopping card actions = %+v, want no Queue", r.Actions)
	}
	_, d, body := rigs.GetEpicDetail(t, h, hs.WebURL, "proj:work")
	if len(d.Stopping) != 1 || d.Stopping[0].Number != "01" {
		t.Errorf("removed detail stopping = %+v (%s), want ticket 01", d.Stopping, body)
	}

	if res, err := h.Client.Queue.Add(ctx, "proj:work", ""); err != nil || res.Refused {
		t.Fatalf("second add: %+v, %v", res, err)
	}
	r = card()
	if len(r.Stopping) != 0 || !r.Queued {
		t.Errorf("requeued card = queued %v stopping %+v, want queued and not stopping", r.Queued, r.Stopping)
	}
}
