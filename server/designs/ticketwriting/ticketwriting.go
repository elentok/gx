// Package ticketwriting holds the rules that turn a Design's progress file and
// its sessions' subagent runs into the ticket-writing progress.
package ticketwriting

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/wire"
	wiretw "github.com/elentok/gx/server/wire/ticketwriting"
	"github.com/elentok/gx/tickets/ticketspec"
)

// Run is one subagent run and the Design session it ran in.
type Run struct {
	SessionID string
	chat.SubagentRun
}

// Main is the Design's main session.
type Main struct {
	SessionID string
	// Codex is whether the session runs Codex, which names a writer by task_name.
	Codex       bool
	Working     bool
	CurrentCall *wire.SessionInFlightTool
}

// Published is where a drafted ticket was published.
type Published struct {
	ID string
	// Slice is the address of the Slice holding it, empty for none to show.
	Slice string
}

// Input is what the state of ticket writing is derived from.
type Input struct {
	Rows []ticketspec.TicketProgress
	// Order lists the manifest's slugs in publish order.
	Order []string
	// Published holds each published ticket by its slug.
	Published map[string]Published
	// Runs are the runs of every Design session of the map.
	Runs []Run
	Main Main
	// StartedAt is when the drafts manifest was first written.
	StartedAt time.Time
}

// Build derives the writers, by number, their tickets, in publish order, and the
// totals.
func Build(in Input) wiretw.TicketWriting {
	position := map[string]int{}
	for i, slug := range in.Order {
		position[slug] = i + 1
	}
	rows := slices.Clone(in.Rows)
	slices.SortStableFunc(rows, func(a, b ticketspec.TicketProgress) int {
		return cmp.Or(cmp.Compare(a.Writer, b.Writer), cmp.Compare(position[a.Slug], position[b.Slug]))
	})
	runs := newestRuns(in.Runs)

	out := wiretw.TicketWriting{Writers: []wiretw.TicketWriter{}, Total: len(rows)}
	for len(rows) > 0 {
		number := rows[0].Writer
		n := slices.IndexFunc(rows, func(r ticketspec.TicketProgress) bool { return r.Writer != number })
		if n < 0 {
			n = len(rows)
		}
		own := rows[:n]
		rows = rows[n:]

		handedIn := !slices.ContainsFunc(own, func(r ticketspec.TicketProgress) bool {
			return r.State != ticketspec.ProgressWritten && in.Published[r.Slug].ID == ""
		})
		var w wiretw.TicketWriter
		if number == 0 {
			w = mainWriter(in, handedIn)
		} else {
			run, spawned := runs[number]
			w = subagentWriter(number, run, spawned, handedIn, in.Main.Codex)
		}
		if number == 0 && w.State == wiretw.WriterStateFinished {
			w.EndedAt = stamp(lastHandIn(own))
		}
		for _, r := range own {
			t := draftedTicket(r, position[r.Slug], in.Published[r.Slug], w.State == wiretw.WriterStateFailed)
			switch t.State {
			case wiretw.DraftStatePublished:
				out.Published++
				out.Written++
			case wiretw.DraftStateWritten:
				out.Written++
			case wiretw.DraftStateRefused:
				out.Refused++
			case wiretw.DraftStateNotWritten:
				out.NotWritten++
			}
			w.Tickets = append(w.Tickets, t)
		}
		out.Writers = append(out.Writers, w)
	}
	return out
}

// newestRuns picks each writer number's latest spawn: a retry replaces the run
// before it.
func newestRuns(runs []Run) map[int]Run {
	newest := map[int]Run{}
	for _, r := range runs {
		number, ok := ticketspec.WriterNumber(r.Record.Label)
		if !ok {
			continue
		}
		if old, ok := newest[number]; !ok || r.Record.StartedAt.After(old.Record.StartedAt) {
			newest[number] = r
		}
	}
	return newest
}

// subagentWriter fails an ended run for a ticket not handed in, whatever
// outcome it ended with, and a run marked Failed regardless. A hand-in with no
// spawn record (after /clear) is finished. A Codex writer is named by its
// task_name, and writer_N before it has one.
func subagentWriter(number int, run Run, spawned, handedIn, codex bool) wiretw.TicketWriter {
	w := wiretw.TicketWriter{Number: number, Name: fmt.Sprintf("writer %d", number)}
	if codex {
		w.Name = fmt.Sprintf("writer_%d", number)
	}
	if ticketspec.IsCodexWriterName(run.Record.Label) {
		w.Name = run.Record.Label
	}
	switch {
	case spawned && !run.Finished:
		w.State = wiretw.WriterStateRunning
		w.CurrentCall, w.CurrentCallPath = run.Record.CurrentCall, run.Record.CurrentCallPath
		w.LastCallAt = stamp(run.Record.LastCallAt)
	case run.Failed:
		w.State = wiretw.WriterStateFailed
	case handedIn:
		w.State = wiretw.WriterStateFinished
	case spawned:
		w.State = wiretw.WriterStateFailed
	default:
		w.State = wiretw.WriterStateWaiting
	}
	if spawned {
		w.SessionID, w.CallID = run.SessionID, run.Record.CallID
		w.StartedAt, w.EndedAt = stamp(run.Record.StartedAt), stamp(run.EndedAt)
	}
	return w
}

func mainWriter(in Input, handedIn bool) wiretw.TicketWriter {
	w := wiretw.TicketWriter{
		Name: "Main agent", State: wiretw.WriterStateWaiting,
		SessionID: in.Main.SessionID, StartedAt: stamp(in.StartedAt),
	}
	switch {
	case handedIn:
		w.State = wiretw.WriterStateFinished
	case in.Main.Working:
		w.State = wiretw.WriterStateRunning
		if c := in.Main.CurrentCall; c != nil {
			w.CurrentCall, w.CurrentCallPath = c.Label, c.Path
		}
	}
	return w
}

// lastHandIn is zero when no row has a hand-in time.
func lastHandIn(rows []ticketspec.TicketProgress) time.Time {
	var last time.Time
	for _, r := range rows {
		if r.HandedInAt.After(last) {
			last = r.HandedInAt
		}
	}
	return last
}

func draftedTicket(r ticketspec.TicketProgress, position int, published Published, writerFailed bool) wiretw.DraftedTicket {
	t := wiretw.DraftedTicket{Title: r.Title, State: wiretw.DraftStateWaiting}
	if position > 0 {
		t.Number = fmt.Sprintf("%02d", position)
	}
	switch {
	case published.ID != "":
		t.Number, t.State, t.Slice = published.ID, wiretw.DraftStatePublished, published.Slice
		return t
	case r.State == ticketspec.ProgressWritten:
		t.State = wiretw.DraftStateWritten
		return t
	case writerFailed:
		t.State = wiretw.DraftStateNotWritten
	case r.State == ticketspec.ProgressRefused:
		t.State = wiretw.DraftStateRefused
	}
	t.Problems = len(r.Problems)
	return t
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.RFC3339)
}
