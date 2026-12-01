package judges_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
)

func readyIssues(t *testing.T, store string) []string {
	t.Helper()
	got, err := filepath.Glob(filepath.Join(store, "proj", "ready-follow-ups", "issues", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestSubmit_AReadyResultPublishesTicketsAndArchivesTheFollowUp(t *testing.T) {
	r, _ := judging(t, nil)
	res := readyResult()
	res.Decisions = []string{"used the small store"}

	if got := r.submit(t, judge, judged, res); got.Refused {
		t.Fatalf("refused: %s", got.Message)
	}

	// The epic holds the code review ticket (01), then one ticket per part.
	first := ticketPath(r.h.TicketStore, "ready-follow-ups", "02", "first")
	second := ticketPath(r.h.TicketStore, "ready-follow-ups", "03", "second")
	text := read(t, first)
	for _, want := range []string{
		"# first", "## What to build\n\n### From proj:follow-ups/05", "## Acceptance criteria",
		"## Follow-ups\n\n### From proj:follow-ups/05", "- used the small store (decided by agent)", "#### Evidence\n\ne",
		"type: implement", "status: open", "plain_estimate: 3000", "expected_context_window: 4470",
		"original_address:", "proj:follow-ups/05",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("first ticket lacks %q:\n%s", want, text)
		}
	}
	if got := readyepic.Decisions(text)["proj:follow-ups/05"]; len(got) != 1 || got[0] != "used the small store" {
		t.Errorf("decisions read back = %q", got)
	}
	if tk, err := schema.ParseTicket(second); err != nil || len(tk.BlockedBy) != 1 || tk.BlockedBy[0] != "02" {
		t.Errorf("second ticket blocked_by = %v (err %v), want [02]", tk.BlockedBy, err)
	}
	epic := read(t, filepath.Join(r.h.TicketStore, "proj", "ready-follow-ups", "ticket.md"))
	if !strings.Contains(epic, readyepic.OpenSummary) {
		t.Errorf("epic = %s, want the open Summary", epic)
	}
	paths := archivedPaths(t, r.h.TicketStore)
	if len(paths) != 1 {
		t.Fatalf("archived = %q, want the follow-up", paths)
	}
	want := "- reason: promoted\n- note: promoted to proj:ready-follow-ups/02, proj:ready-follow-ups/03\n"
	if got := read(t, paths[0]); !strings.Contains(got, want) {
		t.Errorf("archived follow-up = %s, want the resolution %q", got, want)
	}
}

func TestSubmit_AReadyResultWithoutChoicesHasNoDecisionsPart(t *testing.T) {
	r, _ := judging(t, nil)
	if got := r.submit(t, judge, judged, readyResult()); got.Refused {
		t.Fatalf("refused: %s", got.Message)
	}
	if text := read(t, ticketPath(r.h.TicketStore, "ready-follow-ups", "02", "first")); strings.Contains(text, "#### Decisions") {
		t.Errorf("ticket has a Decisions part:\n%s", text)
	}
}

func TestSubmit_AFailedPublishLeavesNoTicketAndNoArchivedFollowUp(t *testing.T) {
	r, _ := judging(t, nil)
	// A done follow-up is one the close refuses, after the tickets were written.
	if err := schema.UpdateTicket(judgedPath(r.h.TicketStore), func(tk *schema.Ticket) { tk.Status = schema.StatusDone }); err != nil {
		t.Fatal(err)
	}

	got := r.submit(t, judge, judged, readyResult())

	if !got.Refused || !strings.Contains(got.Message, "only draft or open") {
		t.Fatalf("got %+v, want the close refusal", got)
	}
	for _, p := range readyIssues(t, r.h.TicketStore) {
		if !strings.HasSuffix(p, "code-review.md") {
			t.Errorf("ticket %s was left behind", p)
		}
	}
	if paths := archivedPaths(t, r.h.TicketStore); len(paths) > 0 {
		t.Errorf("archived = %q, want none", paths)
	}
	if _, err := os.Stat(judgedPath(r.h.TicketStore)); err != nil {
		t.Errorf("follow-up: %v, want it still open", err)
	}
}
