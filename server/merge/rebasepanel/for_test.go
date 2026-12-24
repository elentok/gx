package rebasepanel

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire/rebaseprogress"
	"github.com/elentok/gx/tickets"
)

// logged is a ticket store whose epic-a run log holds log.
func logged(t *testing.T, log []runlog.Event) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(runlog.RunLogPath(dir, "epic-a")), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, e := range log {
		if err := runlog.AppendEvent(dir, "epic-a", e); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestFor_ReadsTheRunLogAndTheEpic(t *testing.T) {
	dir := logged(t, started())
	live := rebaseprogress.RebaseProgress{TicketsTotal: 2, CurrentTicket: "01", Branches: []string{"01", "02"}}
	src := Sources{
		Dir:     func(string) (string, error) { return dir, nil },
		Live:    func(queue.RootRef) (rebaseprogress.RebaseProgress, bool) { return live, true },
		OldBase: func(queue.RootRef, tickets.Epic) []string { return []string{"02"} },
	}
	e := tickets.Epic{Name: "epic-a", Tickets: []tickets.Ticket{
		{Identifier: "01", Title: "First", Status: "claimed"}, {Identifier: "02", Status: "claimed"},
	}}

	p := For(src)(queue.RootRef{Project: "proj", Epic: "epic-a"}, e)

	if p == nil {
		t.Fatal("For = nil, want a panel")
	}
	equal(t, "status", p.Status, "Rebasing on main · step 3 of 4")
	equal(t, "current ticket", p.Steps[ticketBranches].SubLine, "01 First")
	equalLabels(t, p.TicketLabels, map[string]string{"01": "rebasing", "02": "running · old base"})
}

func TestFor_FailedRebaseStopsTheUnfinishedTickets(t *testing.T) {
	dir := logged(t, started(ev(events.RebaseFailed, "", "tickets: boom")))
	src := Sources{Dir: func(string) (string, error) { return dir, nil }}
	e := tickets.Epic{Name: "epic-a", Tickets: []tickets.Ticket{{Identifier: "01", Status: "done"}, {Identifier: "02", Status: "open"}}}

	p := For(src)(queue.RootRef{Project: "proj", Epic: "epic-a"}, e)

	if p == nil {
		t.Fatal("For = nil, want a panel")
	}
	equal(t, "status", p.Status, "Rebase on main failed")
	equalLabels(t, p.TicketLabels, map[string]string{"02": "stopped"})
}

func TestFor_PausedAndBlockedTicketsKeepTheirOwnState(t *testing.T) {
	// 01 and 04 are paused, 02 is blocked by 01, 03 is open.
	e := tickets.Epic{Name: "epic-a", Tickets: []tickets.Ticket{
		{Identifier: "01", Title: "Ask", Status: "paused"},
		{Identifier: "02", Status: "open", BlockedBy: []string{"01"}},
		{Identifier: "03", Status: "open"},
		{Identifier: "04", Status: "paused"},
	}}
	moving := []string{"01", "03", "04"}
	panel := func(t *testing.T, log []runlog.Event, live rebaseprogress.RebaseProgress, old []string) *rebaseprogress.RebasePanel {
		t.Helper()
		dir := logged(t, log)
		p := For(Sources{
			Dir:     func(string) (string, error) { return dir, nil },
			Live:    func(queue.RootRef) (rebaseprogress.RebaseProgress, bool) { return live, true },
			OldBase: func(queue.RootRef, tickets.Epic) []string { return old },
		})(queue.RootRef{Project: "proj", Epic: "epic-a"}, e)
		if p == nil {
			t.Fatal("For = nil, want a panel")
		}
		return p
	}

	t.Run("failed", func(t *testing.T) {
		p := panel(t, started(ev(events.RebaseFailed, "", "tickets: boom")), rebaseprogress.RebaseProgress{}, nil)
		equalLabels(t, p.TicketLabels, map[string]string{"03": "stopped"})
	})
	for name, tc := range map[string]struct {
		live rebaseprogress.RebaseProgress
		old  []string
		want map[string]string
	}{
		"waiting":     {rebaseprogress.RebaseProgress{Branches: moving}, nil, map[string]string{"03": "stopped"}},
		"current":     {rebaseprogress.RebaseProgress{Branches: moving, CurrentTicket: "01"}, nil, map[string]string{"01": "rebasing", "03": "stopped"}},
		"rebased":     {rebaseprogress.RebaseProgress{Branches: moving, Rebased: []string{"01"}}, nil, map[string]string{"03": "stopped"}},
		"on old base": {rebaseprogress.RebaseProgress{Branches: moving}, []string{"01"}, map[string]string{"03": "stopped"}},
	} {
		t.Run("running "+name, func(t *testing.T) {
			equalLabels(t, panel(t, started(), tc.live, tc.old).TicketLabels, tc.want)
		})
	}
	t.Run("finished", func(t *testing.T) {
		p := panel(t, started(ev(events.RebaseFinished, "", "")), rebaseprogress.RebaseProgress{}, []string{"01"})
		equalLabels(t, p.TicketLabels, map[string]string{})
		equal(t, "sub-line", p.Steps[ticketBranches].SubLine, "01 Ask is still on the old base")
	})
}
