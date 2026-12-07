package main

import (
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/wire"
	wiretw "github.com/elentok/gx/server/wire/ticketwriting"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

func (r *running) ticketWriting(t *testing.T) wiretw.TicketWriting {
	t.Helper()
	d, err := apiclient.New(r.Socket).Reads.EpicDetail(context.Background(), "demo:design-epic")
	if err != nil {
		t.Fatal(err)
	}
	if d.TicketWriting == nil {
		t.Fatal("detail has no ticket_writing")
	}
	return *d.TicketWriting
}

func TestTicketWriters_Writing(t *testing.T) {
	t.Parallel()
	r := startWith(t, "ticket-writers", nil, "--shape", "writing")

	got := r.ticketWriting(t)
	if got.Total != 14 || got.Written != 5 || got.Refused != 2 {
		t.Errorf("totals = %d of %d written, %d refused, want 5 of 14 and 2", got.Written, got.Total, got.Refused)
	}
	var writers []string
	for _, w := range got.Writers {
		var rows []string
		for _, ticket := range w.Tickets {
			rows = append(rows, fmt.Sprintf("%s %s %d", ticket.Number, ticket.State, ticket.Problems))
		}
		if r.Subagents == nil || w.SessionID != r.Subagents.SessionID || w.CallID != r.Subagents.Calls[fmt.Sprintf("writer%d", w.Number)] {
			t.Errorf("writer %d session %q call %q, output = %+v", w.Number, w.SessionID, w.CallID, r.Subagents)
		}
		writers = append(writers, fmt.Sprintf("%s %s %q: %s", w.Name, w.State, w.CurrentCall, strings.Join(rows, ", ")))
	}
	want := []string{
		`writer 1 running "Write .scratch/ticket-drafts/05-run-state.md": 01 written 0, 02 written 0, 05 refused 2, 09 waiting 0, 13 waiting 0`,
		`writer 2 running "gx tickets submit 07-writer-rows.md": 03 written 0, 06 written 0, 07 waiting 0, 10 waiting 0, 12 waiting 0`,
		`writer 3 running "Write .scratch/ticket-drafts/08-list-card.md": 04 written 0, 08 refused 1, 11 waiting 0, 14 waiting 0`,
	}
	if !slices.Equal(writers, want) {
		t.Errorf("writers =\n%s\nwant\n%s", strings.Join(writers, "\n"), strings.Join(want, "\n"))
	}

	submit := exec.Command(fixturetest.GxBin, "tickets", "draft", "submit", "demo:design-epic-impl", "writer-rows")
	// r.Env has no PATH, and submit shells out to git.
	submit.Dir, submit.Env = r.Repo(), append(slices.Clone(r.Env), "PATH="+os.Getenv("PATH"))
	if out, err := submit.CombinedOutput(); err != nil {
		t.Fatalf("draft submit: %v\n%s", err, out)
	}
	if after := r.ticketWriting(t); after.Written != 6 {
		t.Errorf("written after one more submit = %d, want 6", after.Written)
	}
}

func TestTicketWriters_Question(t *testing.T) {
	t.Parallel()
	r := startWith(t, "ticket-writers", nil, "--shape", "question")

	if got := r.ticketWriting(t); got.Written != 5 {
		t.Errorf("written = %d, want 5", got.Written)
	}
	if r.Subagents == nil {
		t.Fatal("output has no subagents")
	}
	chat, err := apiclient.New(r.Socket).Sessions.Chat(context.Background(), r.Subagents.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	var open []string
	for _, card := range chat.Questions {
		for _, q := range card.Questions {
			var labels []string
			for _, o := range q.Options {
				labels = append(labels, o.Label)
			}
			open = append(open, fmt.Sprintf("%s %s %q: %s (recommended %s)", card.Source, q.Label, q.Title, strings.Join(labels, " | "), q.Recommended))
		}
	}
	want := []string{`round 1 "Where should the per-ticket writing state live?": Keep it in the run folder | Store it beside the map (recommended b)`}
	if !slices.Equal(open, want) {
		t.Errorf("open questions =\n%s\nwant\n%s", strings.Join(open, "\n"), strings.Join(want, "\n"))
	}

	client := apiclient.New(r.Socket)
	sessions, err := client.Sessions.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(sessions, func(s wire.SessionInfo) bool { return s.ID == r.Subagents.SessionID })
	if i < 0 || !sessions[i].Actionable.Grilling {
		t.Errorf("session %s has no Grilling actionable in %+v", r.Subagents.SessionID, sessions)
	}
	list, err := client.Reads.Epics(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	j := slices.IndexFunc(list.Epics, func(e wire.EpicListRow) bool { return slices.Contains(e.Addresses, "demo:design-epic") })
	if j < 0 {
		t.Fatalf("no row for demo:design-epic in %+v", list.Epics)
	}
	if row := list.Epics[j]; row.Section != wire.SectionNeedsYou || row.Working {
		t.Errorf("row = section %q working %v, want needs-you and not working", row.Section, row.Working)
	}
}

// writerRows is one line per writer: name, state, then its tickets.
func writerRows(got wiretw.TicketWriting) []string {
	var writers []string
	for _, w := range got.Writers {
		var rows []string
		for _, ticket := range w.Tickets {
			rows = append(rows, fmt.Sprintf("%s %s %d", ticket.Number, ticket.State, ticket.Problems))
		}
		writers = append(writers, fmt.Sprintf("%s %s: %s", w.Name, w.State, strings.Join(rows, ", ")))
	}
	return writers
}

func checkWriterRows(t *testing.T, got wiretw.TicketWriting, want ...string) {
	t.Helper()
	if rows := writerRows(got); !slices.Equal(rows, want) {
		t.Fatalf("writers =\n%s\nwant\n%s", strings.Join(rows, "\n"), strings.Join(want, "\n"))
	}
}

func between(t *testing.T, from, to string) time.Duration {
	t.Helper()
	start, err := time.Parse(time.RFC3339, from)
	if err != nil {
		t.Fatal(err)
	}
	end, err := time.Parse(time.RFC3339, to)
	if err != nil {
		t.Fatal(err)
	}
	return end.Sub(start)
}

// age is how long ago stamp was.
func age(t *testing.T, stamp string) time.Duration {
	t.Helper()
	return between(t, stamp, time.Now().Format(time.RFC3339))
}

func TestTicketWriters_Failed(t *testing.T) {
	t.Parallel()
	r := startWith(t, "ticket-writers", nil, "--shape", "failed")

	got := r.ticketWriting(t)
	if got.Total != 14 || got.Written != 10 || got.NotWritten != 3 || got.Refused != 0 {
		t.Errorf("totals = %d of %d written, %d not written, %d refused, want 10 of 14, 3 and 0", got.Written, got.Total, got.NotWritten, got.Refused)
	}
	// Writer 2's Claude run ended with no outcome: its unwritten tickets fail it.
	checkWriterRows(t, got,
		"writer 1 running: 01 written 0, 02 written 0, 05 written 0, 09 written 0, 13 waiting 0",
		"writer 2 failed: 03 written 0, 06 written 0, 07 not written 2, 10 not written 0, 12 not written 0",
		"writer 3 finished: 04 written 0, 08 written 0, 11 written 0, 14 written 0",
	)
	// The running writer's time grows from the mock's as the fixture runs.
	if ran := age(t, got.Writers[0].StartedAt); ran < 8*time.Minute+41*time.Second || ran > 11*time.Minute {
		t.Errorf("writer 1 has run %s, want from 8m41s", ran)
	}
	for i, want := range map[int]time.Duration{1: 6*time.Minute + 28*time.Second, 2: 7*time.Minute + 44*time.Second} {
		if w := got.Writers[i]; between(t, w.StartedAt, w.EndedAt) != want {
			t.Errorf("%s ran %s to %s, want %s", w.Name, w.StartedAt, w.EndedAt, want)
		}
	}
}

func TestTicketWriters_Waiting(t *testing.T) {
	t.Parallel()
	r := startWith(t, "ticket-writers", nil, "--shape", "waiting")

	got := r.ticketWriting(t)
	checkWriterRows(t, got,
		"writer 1 running: 01 written 0, 02 written 0, 05 refused 2, 09 waiting 0, 13 waiting 0",
		"writer 2 running: 03 written 0, 06 written 0, 07 waiting 0, 10 waiting 0, 12 waiting 0",
		"writer 3 waiting: 04 written 0, 08 refused 1, 11 waiting 0, 14 waiting 0",
	)
	if r.Subagents == nil || got.Writers[1].CallID != r.Subagents.Calls["writer2"] {
		t.Errorf("writer 2 call = %q, want the retry, output = %+v", got.Writers[1].CallID, r.Subagents)
	}
	if got.Writers[2].CallID != "" {
		t.Errorf("waiting writer has call %q", got.Writers[2].CallID)
	}
	for i, want := range []time.Duration{30 * time.Minute, 10 * time.Minute} {
		w := got.Writers[i]
		if quiet := age(t, w.LastCallAt); quiet < want || quiet > want+2*time.Minute {
			t.Errorf("%s last called %s ago, want %s", w.Name, quiet, want)
		}
	}
}

func TestTicketWriters_Codex(t *testing.T) {
	t.Parallel()
	r := startWith(t, "ticket-writers", nil, "--shape", "codex")

	got := r.ticketWriting(t)
	checkWriterRows(t, got,
		"writer_1 running: 01 written 0, 02 waiting 0",
		"writer_2 running: 03 written 0, 04 waiting 0",
		"writer_3 running: 05 written 0, 06 waiting 0",
		"writer_4 waiting: 07 waiting 0, 08 waiting 0",
		"writer_5 finished: 09 written 0, 10 written 0",
		"writer_6 failed: 11 written 0, 12 not written 0",
		"writer_7 failed: 13 not written 0, 14 not written 0",
	)
	for _, w := range got.Writers {
		if r.Subagents == nil || w.CallID != r.Subagents.Calls[fmt.Sprintf("writer%d", w.Number)] {
			t.Errorf("%s call = %q, output = %+v", w.Name, w.CallID, r.Subagents)
		}
	}
}

func TestTicketWriters_Published(t *testing.T) {
	t.Parallel()
	r := startWith(t, "ticket-writers", nil, "--shape", "published")

	got := r.ticketWriting(t)
	if got.Total != 14 || got.Written != 14 || got.Published != 14 {
		t.Errorf("totals = %d of %d written, %d published, want 14 of 14 and 14", got.Written, got.Total, got.Published)
	}
	checkWriterRows(t, got,
		"writer 1 finished: 01 published 0, 02 published 0, 05 published 0, 09 published 0, 13 published 0",
		"writer 2 finished: 03 published 0, 06 published 0, 07 published 0, 10 published 0, 12 published 0",
		"writer 3 finished: 04 published 0, 08 published 0, 11 published 0, 14 published 0",
	)
	if w := got.Writers[0]; between(t, w.StartedAt, w.EndedAt) != 11*time.Minute+2*time.Second {
		t.Errorf("writer 1 ran %s to %s, want 11m2s", w.StartedAt, w.EndedAt)
	}
	if rows := rowsPerSlice(got); !maps.Equal(rows, map[string]int{"": 14}) {
		t.Errorf("rows per Slice of a one-Slice Design = %v, want none with an address", rows)
	}
}

func rowsPerSlice(got wiretw.TicketWriting) map[string]int {
	rows := map[string]int{}
	for _, w := range got.Writers {
		for _, ticket := range w.Tickets {
			rows[ticket.Slice]++
		}
	}
	return rows
}

func TestTicketWriters_Split(t *testing.T) {
	t.Parallel()
	r := startWith(t, "ticket-writers", nil, "--shape", "split")

	got := r.ticketWriting(t)
	if got.Total != 14 || got.Written != 14 || got.Published != 14 {
		t.Errorf("totals = %d of %d written, %d published, want 14 of 14 and 14", got.Written, got.Total, got.Published)
	}
	want := map[string]int{"demo:design-epic-impl-1": 7, "demo:design-epic-impl-2": 7}
	if rows := rowsPerSlice(got); !maps.Equal(rows, want) {
		t.Errorf("rows per Slice = %v, want %v", rows, want)
	}
}

func TestTicketWriters_Main(t *testing.T) {
	t.Parallel()
	r := startWith(t, "ticket-writers", nil, "--shape", "main")

	got := r.ticketWriting(t)
	if got.Total != 3 || got.Written != 1 || got.Refused != 1 {
		t.Errorf("totals = %d of %d written, %d refused, want 1 of 3 and 1", got.Written, got.Total, got.Refused)
	}
	checkWriterRows(t, got, "Main agent running: 01 written 0, 02 refused 1, 03 waiting 0")
	w := got.Writers[0]
	if w.Number != 0 || w.CallID != "" || w.CurrentCall != "Write .scratch/ticket-drafts/02-writer-split.md" {
		t.Errorf("main writer number %d call id %q current call %q", w.Number, w.CallID, w.CurrentCall)
	}
	started, err := time.Parse(time.RFC3339, w.StartedAt)
	if ran := time.Since(started); err != nil || ran < 96*time.Second || ran > 4*time.Minute {
		t.Errorf("main writer started_at %q, want 1m36s before the seed", w.StartedAt)
	}
}

func TestTicketWriters_BadShapeFails(t *testing.T) {
	t.Parallel()
	const want = "known: writing, planning, question, failed, waiting, codex, published, split, main"
	out, err := exec.Command(fixturetest.FixtureBin, "--gx", fixturetest.GxBin, "--fakeclaude", fixturetest.FakeBin,
		"--fakegh", fixturetest.FakeGHBin, "--shape", "bogus", "ticket-writers").CombinedOutput()
	if err == nil || !strings.Contains(string(out), want) {
		t.Fatalf("--shape bogus: err = %v, output = %q, want %q", err, out, want)
	}
}
