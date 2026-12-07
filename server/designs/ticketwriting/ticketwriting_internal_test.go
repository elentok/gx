package ticketwriting

import (
	"reflect"
	"testing"
	"time"

	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/wire"
	wiretw "github.com/elentok/gx/server/wire/ticketwriting"
	"github.com/elentok/gx/tickets/ticketspec"
	"github.com/elentok/gx/transcript"
)

var base = time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC)

func at(min int) time.Time { return base.Add(time.Duration(min) * time.Minute) }

func stampAt(min int) string { return at(min).Format(time.RFC3339) }

func row(slug string, writer int, state ticketspec.ProgressState, problems ...string) ticketspec.TicketProgress {
	return ticketspec.TicketProgress{Slug: slug, Title: "T " + slug, Writer: writer, State: state, Problems: problems}
}

func handedInAt(r ticketspec.TicketProgress, min int) ticketspec.TicketProgress {
	r.HandedInAt = at(min)
	return r
}

// running is a run that started at min and still works.
func running(session, call, label string, min int) Run {
	return Run{SessionID: session, SubagentRun: chat.SubagentRun{Record: transcript.TaskRecord{
		CallID: call, Label: label, StartedAt: at(min),
		CurrentCall: "ls", CurrentCallPath: "/x", LastCallAt: at(min + 1),
	}}}
}

// ended is a run that started at min and ended two minutes later.
func ended(session, call, label string, min int, outcome string) Run {
	r := running(session, call, label, min)
	r.Finished, r.Outcome, r.EndedAt = true, outcome, at(min+2)
	return r
}

func ticket(number, slug string, state wiretw.DraftState, problems int) wiretw.DraftedTicket {
	return wiretw.DraftedTicket{Number: number, Title: "T " + slug, State: state, Problems: problems}
}

func endedWriter(state wiretw.WriterState, tickets ...wiretw.DraftedTicket) wiretw.TicketWriter {
	return wiretw.TicketWriter{Number: 1, Name: "writer 1", State: state, SessionID: "s1", CallID: "c1",
		StartedAt: stampAt(0), EndedAt: stampAt(2), Tickets: tickets}
}

func TestBuild_Writers(t *testing.T) {
	t.Parallel()
	const (
		waiting = ticketspec.ProgressWaiting
		written = ticketspec.ProgressWritten
		refused = ticketspec.ProgressRefused
	)
	oneRow := []ticketspec.TicketProgress{row("a", 1, waiting)}
	runningWriter := func(session, call string, min int) wiretw.TicketWriter {
		return wiretw.TicketWriter{Number: 1, Name: "writer 1", State: wiretw.WriterStateRunning,
			SessionID: session, CallID: call, CurrentCall: "ls", CurrentCallPath: "/x",
			StartedAt: stampAt(min), LastCallAt: stampAt(min + 1),
			Tickets: []wiretw.DraftedTicket{ticket("01", "a", wiretw.DraftStateWaiting, 0)}}
	}
	mainWriter := func(state wiretw.WriterState, ticketState wiretw.DraftState) wiretw.TicketWriter {
		return wiretw.TicketWriter{Number: 0, Name: "Main agent", State: state, SessionID: "m",
			StartedAt: stampAt(-5), Tickets: []wiretw.DraftedTicket{ticket("01", "a", ticketState, 0)}}
	}
	runningMain := mainWriter(wiretw.WriterStateRunning, wiretw.DraftStateWaiting)
	runningMain.CurrentCall, runningMain.CurrentCallPath = "edit", "/y"
	working := Main{SessionID: "m", Working: true, CurrentCall: &wire.SessionInFlightTool{Label: "edit", Path: "/y"}}
	idle := Main{SessionID: "m", CurrentCall: working.CurrentCall}

	tests := []struct {
		name string
		rows []ticketspec.TicketProgress
		runs []Run
		main Main
		want []wiretw.TicketWriter
	}{
		{
			name: "no spawn is waiting",
			rows: oneRow,
			runs: []Run{running("s1", "c2", "writer 2", 0), running("s1", "c12", "writer 12", 0), running("s1", "c", "the writer 1", 0)},
			want: []wiretw.TicketWriter{{Number: 1, Name: "writer 1", State: wiretw.WriterStateWaiting,
				Tickets: []wiretw.DraftedTicket{ticket("01", "a", wiretw.DraftStateWaiting, 0)}}},
		},
		{
			name: "running",
			rows: oneRow,
			runs: []Run{running("s1", "c1", "writer 1: parser", 0)},
			want: []wiretw.TicketWriter{runningWriter("s1", "c1", 0)},
		},
		{
			name: "newest spawn wins across sessions",
			rows: oneRow,
			runs: []Run{running("s2", "new", "writer 1", 10), ended("s1", "old", "writer 1", 0, "failure")},
			want: []wiretw.TicketWriter{runningWriter("s2", "new", 10)},
		},
		{
			name: "ended with a refused ticket is failed",
			rows: []ticketspec.TicketProgress{row("a", 1, written), row("b", 1, refused, "p1", "p2"), row("c", 1, waiting)},
			runs: []Run{ended("s1", "c1", "writer 1", 0, "success")},
			want: []wiretw.TicketWriter{endedWriter(wiretw.WriterStateFailed,
				ticket("01", "a", wiretw.DraftStateWritten, 0),
				ticket("02", "b", wiretw.DraftStateNotWritten, 2),
				ticket("03", "c", wiretw.DraftStateNotWritten, 0))},
		},
		{
			name: "ended with all written is finished, whatever the outcome",
			rows: []ticketspec.TicketProgress{row("a", 1, written)},
			runs: []Run{ended("s1", "c1", "writer 1", 0, "failure")},
			want: []wiretw.TicketWriter{endedWriter(wiretw.WriterStateFinished, ticket("01", "a", wiretw.DraftStateWritten, 0))},
		},
		{
			name: "no outcome and unwritten is failed",
			rows: oneRow,
			runs: []Run{ended("s1", "c1", "writer 1", 0, "")},
			want: []wiretw.TicketWriter{endedWriter(wiretw.WriterStateFailed, ticket("01", "a", wiretw.DraftStateNotWritten, 0))},
		},
		{
			name: "all written with no spawn is finished with no link",
			rows: []ticketspec.TicketProgress{row("a", 1, written)},
			want: []wiretw.TicketWriter{{Number: 1, Name: "writer 1", State: wiretw.WriterStateFinished,
				Tickets: []wiretw.DraftedTicket{ticket("01", "a", wiretw.DraftStateWritten, 0)}}},
		},
		{
			name: "a codex retry is the same writer, named by its task name",
			rows: oneRow,
			runs: []Run{ended("s1", "old", "writer_1", 0, ""), running("s1", "new", "writer_1_2", 10)},
			want: []wiretw.TicketWriter{func() wiretw.TicketWriter {
				w := runningWriter("s1", "new", 10)
				w.Name = "writer_1_2"
				return w
			}()},
		},
		{
			name: "a stopped codex writer or refused spawn is failed even with all written",
			rows: []ticketspec.TicketProgress{row("a", 1, written)},
			runs: []Run{func() Run {
				r := ended("s1", "c1", "writer_1", 0, "killed")
				r.Failed = true
				return r
			}()},
			want: []wiretw.TicketWriter{func() wiretw.TicketWriter {
				w := endedWriter(wiretw.WriterStateFailed, ticket("01", "a", wiretw.DraftStateWritten, 0))
				w.Name = "writer_1"
				return w
			}()},
		},
		{
			name: "main agent works",
			rows: []ticketspec.TicketProgress{row("a", 0, waiting)},
			main: working,
			want: []wiretw.TicketWriter{runningMain},
		},
		{
			name: "main agent idle never fails",
			rows: []ticketspec.TicketProgress{row("a", 0, waiting)},
			main: idle,
			want: []wiretw.TicketWriter{mainWriter(wiretw.WriterStateWaiting, wiretw.DraftStateWaiting)},
		},
		{
			name: "main agent handed in all, with no hand-in time, has no end",
			rows: []ticketspec.TicketProgress{row("a", 0, written)},
			main: working,
			want: []wiretw.TicketWriter{mainWriter(wiretw.WriterStateFinished, wiretw.DraftStateWritten)},
		},
		{
			name: "a finished main agent ends at its last hand-in",
			rows: []ticketspec.TicketProgress{handedInAt(row("a", 0, written), 7), handedInAt(row("b", 0, written), 3)},
			want: []wiretw.TicketWriter{{Name: "Main agent", State: wiretw.WriterStateFinished,
				StartedAt: stampAt(-5), EndedAt: stampAt(7), Tickets: []wiretw.DraftedTicket{
					ticket("01", "a", wiretw.DraftStateWritten, 0),
					ticket("02", "b", wiretw.DraftStateWritten, 0)}}},
		},
		{
			name: "a waiting codex writer has its task name",
			rows: oneRow,
			main: Main{SessionID: "m", Codex: true},
			want: []wiretw.TicketWriter{{Number: 1, Name: "writer_1", State: wiretw.WriterStateWaiting,
				Tickets: []wiretw.DraftedTicket{ticket("01", "a", wiretw.DraftStateWaiting, 0)}}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := Build(Input{Rows: tt.rows, Order: []string{"a", "b", "c"}, Runs: tt.runs, Main: tt.main, StartedAt: at(-5)})
			if !reflect.DeepEqual(got.Writers, tt.want) {
				t.Errorf("writers = %+v\nwant %+v", got.Writers, tt.want)
			}
		})
	}
}

func TestBuild_NumbersPublishedTicketsAndTotals(t *testing.T) {
	t.Parallel()
	got := Build(Input{
		Rows: []ticketspec.TicketProgress{
			row("w", 2, ticketspec.ProgressWritten),
			row("p", 1, ticketspec.ProgressWaiting),
			row("r", 2, ticketspec.ProgressRefused, "x"),
			row("n", 3, ticketspec.ProgressWaiting),
		},
		// The manifest also holds an entry with no progress row.
		Order:     []string{"r", "other", "w", "p", "n"},
		Published: map[string]Published{"p": {ID: "07"}},
		Runs:      []Run{ended("s1", "c3", "writer 3", 0, "")},
	})
	var tickets [][]wiretw.DraftedTicket
	var states []wiretw.WriterState
	for _, w := range got.Writers {
		tickets = append(tickets, w.Tickets)
		states = append(states, w.State)
	}
	wantTickets := [][]wiretw.DraftedTicket{
		{ticket("07", "p", wiretw.DraftStatePublished, 0)},
		{ticket("01", "r", wiretw.DraftStateRefused, 1), ticket("03", "w", wiretw.DraftStateWritten, 0)},
		{ticket("05", "n", wiretw.DraftStateNotWritten, 0)},
	}
	if !reflect.DeepEqual(tickets, wantTickets) {
		t.Errorf("tickets = %+v\nwant %+v", tickets, wantTickets)
	}
	// A published ticket counts as handed in.
	wantStates := []wiretw.WriterState{wiretw.WriterStateFinished, wiretw.WriterStateWaiting, wiretw.WriterStateFailed}
	if !reflect.DeepEqual(states, wantStates) {
		t.Errorf("states = %v, want %v", states, wantStates)
	}
	totals := []int{got.Total, got.Written, got.Refused, got.NotWritten, got.Published}
	if want := []int{4, 2, 1, 1, 1}; !reflect.DeepEqual(totals, want) {
		t.Errorf("total, written, refused, not written, published = %v, want %v", totals, want)
	}
}

func TestBuild_AllPublishedTotals(t *testing.T) {
	t.Parallel()
	got := Build(Input{
		// The progress rows may lag the publish.
		Rows:      []ticketspec.TicketProgress{row("a", 1, ticketspec.ProgressWritten), row("b", 2, ticketspec.ProgressRefused, "x")},
		Order:     []string{"a", "b"},
		Published: map[string]Published{"a": {ID: "01"}, "b": {ID: "02"}},
	})
	totals := []int{got.Total, got.Written, got.Refused, got.NotWritten, got.Published}
	if want := []int{2, 2, 0, 0, 2}; !reflect.DeepEqual(totals, want) {
		t.Errorf("total, written, refused, not written, published = %v, want %v", totals, want)
	}
}
