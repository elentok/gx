package prflow_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/schema"
)

const stoppedWords = "You stopped opening the PR"

// failingOpenRig is an epic in Opening PR whose last attempt left a reason.
func failingOpenRig(t *testing.T) *rigs.PRFlow {
	t.Helper()
	f := openRig(t, goodText)
	f.GH.Update(func(s *ghfake.State) { s.LoggedOut = true })
	f.Rescan(t)
	f.Tick(t)
	if f.H.Server.PR.PROpenBlock(epicRoot) == "" {
		t.Fatal("no reason kept for the failed open")
	}
	wantState(t, f, wire.EpicStateOpeningPR)
	return f
}

func stopEntries(t *testing.T, f *rigs.PRFlow) (n int) {
	t.Helper()
	for _, k := range kinds(t, f) {
		if k == prflow.KindPRStopped {
			n++
		}
	}
	return n
}

func TestStopOpeningPR_EndsAFailingOpen(t *testing.T) {
	f := failingOpenRig(t)
	queued := queuedItems(t, f)
	entries := len(kinds(t, f))

	res, err := f.H.Client.Tickets.EpicStopOpeningPR(context.Background(), "proj:epic-a")
	if err != nil || res.Refused {
		t.Fatalf("stop = %+v, %v", res, err)
	}

	if got := kinds(t, f); len(got) != entries+1 || stopEntries(t, f) != 1 {
		t.Errorf("entries = %v, want one stop entry added", got)
	}
	if got := f.H.Server.PR.PROpenBlock(epicRoot); got != "" {
		t.Errorf("reason = %q, want cleared", got)
	}
	e := tickets.LoadEpicAt(f.EpicDir())
	if e.MergeBlockKind != "" || e.PRNumber != 0 {
		t.Errorf("epic changed: block %q, pr %d", e.MergeBlockKind, e.PRNumber)
	}
	if got := queuedItems(t, f); got != queued {
		t.Errorf("queued items = %d, want %d", got, queued)
	}
	wantState(t, f, wire.EpicStateAwaitingPR)
	list := prflow.List("proj", e)
	if !slices.ContainsFunc(list, func(a wire.PRActivityEntry) bool { return a.Text == stoppedWords }) {
		t.Errorf("activity %+v lacks %q", list, stoppedWords)
	}
}

func TestStopOpeningPR_Refusals(t *testing.T) {
	withText := func(t *testing.T) *rigs.PRFlow { return openRig(t, goodText) }
	withPR := func(t *testing.T) *rigs.PRFlow {
		f := openRig(t, goodText)
		if err := epicstamp.StampEpicFields(f.EpicDir(), map[string]any{"pr_number": 5, "pr_url": prURL}); err != nil {
			t.Fatal(err)
		}
		f.Rescan(t)
		return f
	}
	cases := map[string]struct {
		rig    func(t *testing.T) *rigs.PRFlow
		req    wire.QueueRequest
		reason string
	}{
		"not opening": {
			rig:    func(t *testing.T) *rigs.PRFlow { return openRig(t, "") },
			req:    wire.QueueRequest{Address: "proj:epic-a"},
			reason: wire.ReasonNotOpeningPR,
		},
		"has a PR":     {rig: withPR, req: wire.QueueRequest{Address: "proj:epic-a"}, reason: wire.ReasonHasPR},
		"unknown epic": {rig: withText, req: wire.QueueRequest{Address: "proj:nope"}, reason: wire.ReasonUnknownTicket},
		"bad address":  {rig: withText, req: wire.QueueRequest{Address: "nope"}, reason: wire.ReasonInvalidAddress},
		"stale page": {
			rig:    withText,
			req:    wire.QueueRequest{Address: "proj:epic-a", State: string(wire.EpicStateAwaitingPR)},
			reason: wire.ReasonStale,
		},
		"PR opened since the page showed it": {
			rig:    withPR,
			req:    wire.QueueRequest{Address: "proj:epic-a", State: string(wire.EpicStateOpeningPR)},
			reason: wire.ReasonStale,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := tc.rig(t)
			res, err := f.H.Server.PR.StopOpeningPR(tc.req)
			if err != nil {
				t.Fatal(err)
			}
			if !res.Refused || res.Reason != tc.reason {
				t.Errorf("result = %+v, want refusal %q", res, tc.reason)
			}
			if n := stopEntries(t, f); n != 0 {
				t.Errorf("stop entries = %d, want 0", n)
			}
		})
	}
}

func TestLatestText_AStopEntryDropsOnlyAnOlderText(t *testing.T) {
	cases := map[string]struct {
		stopped time.Duration
		want    bool
	}{
		"stopped after the text":  {stopped: time.Hour, want: false},
		"stopped before the text": {stopped: -time.Hour, want: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := openRig(t, "")
			finishText(t, f, "epic-a", goodText)
			appendStop(t, f, time.Now().Add(tc.stopped))
			if _, _, ok := prflow.LatestText(f.EpicDir()); ok != tc.want {
				t.Errorf("LatestText ok = %v, want %v", ok, tc.want)
			}
		})
	}
}

func appendStop(t *testing.T, f *rigs.PRFlow, at time.Time) {
	t.Helper()
	if err := prflow.Append(f.EpicDir(), prflow.Entry{Kind: prflow.KindPRStopped, Time: at}); err != nil {
		t.Fatal(err)
	}
}

func TestTryAgain_AnAbandonedTextStaysAbandoned(t *testing.T) {
	for name, kind := range map[string]prflow.Kind{
		"stopped opening": prflow.KindPRStopped,
		"PR closed":       prflow.KindPRClosed,
	} {
		t.Run(name, func(t *testing.T) {
			f := openRig(t, goodText, rigs.PRFlowOpts{Paused: true})
			if err := prflow.Append(f.EpicDir(), prflow.Entry{Kind: kind, Time: time.Now()}); err != nil {
				t.Fatal(err)
			}
			pauseOnPRText(t, f)
			f.Rescan(t)

			if res := tryAgain(t, f); res.Refused {
				t.Fatalf("result = %+v", res)
			}
			f.Tick(t)

			if creates(f) != 0 {
				t.Errorf("pr create calls = %d, want 0", creates(f))
			}
			texts := prTextTickets(f)
			if len(texts) != 2 || texts[1].Status != string(schema.StatusOpen) {
				t.Errorf("pr-text tickets = %+v, want a new open one", texts)
			}
			wantState(t, f, wire.EpicStateWritingPRText)
		})
	}
}

func TestAutoPR_AStoppedOpenStaysStoppedUntilAPROpens(t *testing.T) {
	f := autoRig(t, autoOn)
	appendStop(t, f, time.Now())
	f.Rescan(t)
	idle := func() {
		t.Helper()
		f.Tick(t)
		if creates(f) != 0 {
			t.Fatalf("pr create calls = %d, want 0", creates(f))
		}
		if n := len(prTextTickets(f)); n != 1 {
			t.Fatalf("pr-text tickets = %d, want only the stopped one", n)
		}
	}
	idle()
	f.H.Restart(t)
	f.Rescan(t)
	idle()

	if err := prflow.Append(f.EpicDir(), prflow.Entry{Kind: prflow.KindPROpened}); err != nil {
		t.Fatal(err)
	}
	f.Tick(t)
	if n := len(prTextTickets(f)); n != 2 {
		t.Errorf("pr-text tickets = %d, want a new one once a PR opened", n)
	}
}

func TestFollowThrough_ATextNewerThanAStopOpensTheDraft(t *testing.T) {
	f := openRig(t, "")
	appendStop(t, f, time.Now().Add(-time.Hour))
	finishText(t, f, "epic-a", goodText)
	f.Rescan(t)
	f.Tick(t)
	if creates(f) != 1 {
		t.Errorf("pr create calls = %d, want 1", creates(f))
	}
}
