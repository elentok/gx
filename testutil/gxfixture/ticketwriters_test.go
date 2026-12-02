package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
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
}

func TestTicketWriters_BadShapeFails(t *testing.T) {
	t.Parallel()
	const want = "known: writing, planning, question"
	out, err := exec.Command(fixturetest.FixtureBin, "--gx", fixturetest.GxBin, "--fakeclaude", fixturetest.FakeBin,
		"--fakegh", fixturetest.FakeGHBin, "--shape", "bogus", "ticket-writers").CombinedOutput()
	if err == nil || !strings.Contains(string(out), want) {
		t.Fatalf("--shape bogus: err = %v, output = %q, want %q", err, out, want)
	}
}
