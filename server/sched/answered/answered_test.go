package answered

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketlog"
)

func answeredTicket(t *testing.T) tickets.Ticket {
	t.Helper()
	path := filepath.Join(t.TempDir(), "01-held.md")
	body := "---\nid: \"01\"\nstatus: open\ntype: judge\nsession_ids: [\"sess-1\"]\n---\nBody.\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return tickets.Ticket{Path: path}
}

func TestHeldJudge_SessionParsesOnceUntilAFileChanges(t *testing.T) {
	tk := answeredTicket(t)
	before := answeredComputes.Load()

	for range 3 {
		if got := Session(tk); got != "" {
			t.Fatalf("no question yet: got %q", got)
		}
	}
	if n := answeredComputes.Load() - before; n != 1 {
		t.Fatalf("3 calls on an unchanged ticket parsed %d times, want 1", n)
	}

	// An edit of the run log changes the result at the next call.
	if _, err := ticketlog.AppendLog(tk.Path, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "gx", Summary: "Which?"}); err != nil {
		t.Fatal(err)
	}
	if _, err := ticketlog.AppendLog(tk.Path, ticketlog.LogEvent{Type: ticketlog.EventPauseAnswer, Question: 1, Choice: "a"}); err != nil {
		t.Fatal(err)
	}
	if got := Session(tk); got != "sess-1" {
		t.Fatalf("after the answer: got %q, want sess-1", got)
	}

	// An edit of the ticket changes it too, even with the same size.
	if err := os.WriteFile(tk.Path, []byte("---\nid: \"01\"\nstatus: held\ntype: judge\nsession_ids: [\"sess-1\"]\n---\nBody.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(tk.Path, later, later); err != nil {
		t.Fatal(err)
	}
	if got := Session(tk); got != "" {
		t.Fatalf("after the ticket left open: got %q, want empty", got)
	}
}
