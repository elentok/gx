package judges_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// The server's own check refuses here, not a fake one.
func TestSubmit_AMoveOfALiveOrQueuedFollowUpIsRefused(t *testing.T) {
	for name, activate := range map[string]func(t *testing.T, r rig){
		"live": func(_ *testing.T, r rig) {
			r.h.Server.Registry().PutRun("proj:follow-ups", runs.Run{Address: judged.String(), Runner: "headless"})
		},
		"queued": func(t *testing.T, r rig) {
			res, err := r.h.Client.Queue.Add(context.Background(), judged.String(), "claude")
			if err != nil || res.Refused {
				t.Fatalf("queue add = %+v, err = %v", res, err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			r, judgeTicket := judging(t, nil)
			activate(t, r)
			epics := epicNames(t, r.h.TicketStore)

			refusedUnchanged(t, r, judgeTicket, backlogResult(""), "queued or live on the server")

			if got := epicNames(t, r.h.TicketStore); !slices.Equal(got, epics) {
				t.Errorf("epics = %q, want no new Backlog beside %q", got, epics)
			}
		})
	}
}

func TestSubmit_ABacklogResultOutsideFollowUpsIsRefused(t *testing.T) {
	outside := tickets.Address{Project: "proj", Epic: "later", ID: "02"}
	r := start(t, func(store string) {
		write(t, store, outside.Epic, outside.ID, "outside", servertest.TicketOpts{})
	})
	if err := r.judges.Create(judge, outside, ""); err != nil {
		t.Fatal(err)
	}
	if err := r.judges.SaveCheckout(judge, "", r.checkout); err != nil {
		t.Fatal(err)
	}
	path := ticketPath(r.h.TicketStore, outside.Epic, outside.ID, "outside")
	err := schema.UpdateTicket(path, func(tk *schema.Ticket) {
		tk.CurrentJudge, tk.JudgeState = judge.String(), schema.JudgeStateJudging
	})
	if err != nil {
		t.Fatal(err)
	}
	write(t, r.h.TicketStore, judge.Epic, judge.ID, "judge", servertest.TicketOpts{Type: "judge"})
	r.all(t, judge)
	before := read(t, path)
	epics := epicNames(t, r.h.TicketStore)

	got := r.submit(t, judge, outside, backlogResult(""))

	if !got.Refused || got.Message != "only a ticket in follow-ups moves to a Backlog, not "+outside.String() {
		t.Errorf("got %+v, want a refusal of a ticket outside follow-ups", got)
	}
	if after := read(t, path); after != before {
		t.Errorf("ticket = %s, want it unchanged", after)
	}
	if got := epicNames(t, r.h.TicketStore); !slices.Equal(got, epics) {
		t.Errorf("epics = %q, want no new Backlog beside %q", got, epics)
	}
}

func TestSubmit_AResultThatKeepsTheFollowUpPublishesItsChange(t *testing.T) {
	r, _ := judging(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// The setup's own edits are indexed first, so their event is before the snapshot.
	if err := r.h.Client.Tickets.Changed(ctx, judged.String()); err != nil {
		t.Fatal(err)
	}
	snap, err := r.h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	events, err := r.h.Client.Events(ctx, snap.Seq)
	if err != nil {
		t.Fatal(err)
	}

	if got := r.submit(t, judge, judged, questionResult()); got.Refused {
		t.Fatalf("refused: %s", got.Message)
	}

	for {
		select {
		case ev := <-events:
			if ev.Type == wire.EventTicketChanged && ev.Address == judged.String() {
				return
			}
		case <-ctx.Done():
			t.Fatal("no ticket-changed event for the follow-up")
		}
	}
}
