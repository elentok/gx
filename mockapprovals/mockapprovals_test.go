package mockapprovals

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

var approval = Approval{Mock: "/p/m.html", State: "empty", Part: "card", Property: "border-radius", Citation: "ticket proj:map/02"}

func fixture(t *testing.T) string {
	t.Helper()
	return writeTicket(t, "# First\n")
}

// writeTicket writes an open ticket with body. servertest cannot be used here:
// server/ticketops imports this package.
func writeTicket(t *testing.T, body string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "proj", "epic-a", "issues")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "01-first.md")
	if err := os.WriteFile(path, []byte("---\nid: \"01\"\nstatus: open\ntype: implement\n---\n"+body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func body(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestWrite_AddsLineAndEventThatRoundTrip(t *testing.T) {
	path := fixture(t)
	if err := Write(path, approval, ticketlog.SourceCLI); err != nil {
		t.Fatal(err)
	}
	evs, err := ticketlog.ReadLog(path)
	if err != nil || len(evs) != 1 || evs[0].Type != ticketlog.EventMockApproval || evs[0].Summary != approval.Key() || evs[0].Note != approval.Citation {
		t.Fatalf("events = %+v, %v", evs, err)
	}
	if got := Backed(body(t, path), evs); len(got) != 1 || got[0] != approval {
		t.Errorf("Backed = %+v", got)
	}
	if err := Write(path, approval, ticketlog.SourceCLI); !errors.Is(err, ErrDuplicate) {
		t.Errorf("second write = %v, want ErrDuplicate", err)
	}
	if evs, _ := ticketlog.ReadLog(path); len(evs) != 1 {
		t.Errorf("a refused duplicate logged %d events", len(evs))
	}
}

func TestWrite_FailedEventWriteLeavesNoLine(t *testing.T) {
	path := fixture(t)
	old := appendEvent
	appendEvent = func(string, ticketlog.LogEvent) error { return errors.New("disk full") }
	t.Cleanup(func() { appendEvent = old })
	if err := Write(path, approval, ticketlog.SourceCLI); err == nil {
		t.Fatal("write succeeded")
	}
	if strings.Contains(body(t, path), Heading) {
		t.Errorf("a line was written:\n%s", body(t, path))
	}
}

func TestBacked_HandWrittenLineHasNoEvent(t *testing.T) {
	path := fixture(t)
	err := schema.UpdateTicketWithBody(path, func(_ *schema.Ticket, b *string) {
		*b = schema.SetSection(*b, Heading, approval.Line())
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := Backed(body(t, path), nil); len(got) != 0 {
		t.Errorf("Backed = %+v, want none", got)
	}
}

func TestUsed(t *testing.T) {
	evs := []ticketlog.LogEvent{{Type: ticketlog.EventMockApproval, Question: 4}, {Type: ticketlog.EventMockApproval}}
	if !Used(evs, 4) || Used(evs, 5) || Used(evs, 0) {
		t.Error("Used must match only a non-zero answered seq")
	}
}
