package ticketsflow

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/tickets/schema"
)

func TestTicketsSet_BehaviourChanged(t *testing.T) {
	repo, project := setupShowProject(t)
	path := filepath.Join(project, "epic", "issues", "02-fix.md")
	writeTicketFile(t, path, "---\nid: \"02\"\nstatus: claimed\ntype: implement\n---\n# Fix\n")
	read := func() (string, string) {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		ticket, err := schema.ParseTicket(path)
		if err != nil {
			t.Fatal(err)
		}
		return ticket.BehaviourChanged, string(raw)
	}

	if got, _ := read(); got != "" {
		t.Fatalf("before any set: behaviour_changed = %q, want unset", got)
	}
	for _, value := range []string{"yes", "no"} {
		if _, err := runIn(t, repo, "tickets", "set", "mine:epic/02", "--behaviour-changed", value); err != nil {
			t.Fatalf("set %s: %v", value, err)
		}
		if got, _ := read(); got != value {
			t.Errorf("behaviour_changed = %q, want %q", got, value)
		}
	}
	_, before := read()
	if _, err := runIn(t, repo, "tickets", "set", "mine:epic/02", "--behaviour-changed", "maybe"); err == nil {
		t.Error("set maybe: no error")
	}
	if _, after := read(); after != before {
		t.Errorf("a refused value changed the ticket:\n%s", after)
	}
}
