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
	n := 0
	c := &Cache{compute: func(tk tickets.Ticket) string {
		n++
		return Session(tk)
	}}

	for range 3 {
		if got := c.Session(tk); got != "" {
			t.Fatalf("no question yet: got %q", got)
		}
	}
	if n != 1 {
		t.Fatalf("3 calls on an unchanged ticket parsed %d times, want 1", n)
	}

	// An edit of the run log changes the result at the next call.
	if _, err := ticketlog.AppendLog(tk.Path, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "gx", Summary: "Which?"}); err != nil {
		t.Fatal(err)
	}
	if _, err := ticketlog.AppendLog(tk.Path, ticketlog.LogEvent{Type: ticketlog.EventPauseAnswer, Question: 1, Choice: "a"}); err != nil {
		t.Fatal(err)
	}
	if got := c.Session(tk); got != "sess-1" {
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
	if got := c.Session(tk); got != "" {
		t.Fatalf("after the ticket left open: got %q, want empty", got)
	}
}

func TestHeldJudge_CacheClearsInsteadOfGrowingPastItsCap(t *testing.T) {
	c := &Cache{cap: 2}
	first, second := answeredTicket(t), answeredTicket(t)
	c.Session(first)
	c.Session(second)

	// A path already held does not clear a full cache.
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(first.Path, later, later); err != nil {
		t.Fatal(err)
	}
	c.Session(first)
	if n := len(c.entries); n != 2 {
		t.Fatalf("after an update the cache holds %d entries, want 2", n)
	}

	c.Session(answeredTicket(t))
	if n := len(c.entries); n != 1 {
		t.Fatalf("after a new path the full cache holds %d entries, want 1", n)
	}
}
