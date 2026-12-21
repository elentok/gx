package prompt_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/tickets/schema"
)

// On a charted map, Continue claims the next ready map ticket and starts the
// run on its address, so each ticket gets its own fresh run.
func TestSessionPrompt_ContinueClaimsTheNextMapTicket(t *testing.T) {
	t.Parallel()
	f := startPromptSession(t)
	store := f.h.TicketStore
	md := "---\nkind: map\ndesign_step: resolve-tickets\n---\n\n## Destination\n\nA place.\n"
	if err := os.WriteFile(filepath.Join(store, "proj", "map", "ticket.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	servertest.WriteTicketWith(t, store, "proj", "map", "01", "first", servertest.TicketOpts{Type: "grilling", Status: "done"})
	servertest.WriteTicketWith(t, store, "proj", "map", "02", "second", servertest.TicketOpts{Type: "grilling", BlockedBy: []string{"03"}})
	servertest.WriteTicketWith(t, store, "proj", "map", "03", "third", servertest.TicketOpts{Type: "grilling"})

	if res := f.cont(t); res.Refused {
		t.Fatalf("continue = %+v", res)
	}
	waitForSubmitted(t, f.conv, "\"/clear\"\n\"/gx-design proj:map/03\"\n")
	claimed, err := schema.ParseTicket(filepath.Join(store, "proj", "map", "issues", "03-third.md"))
	if err != nil {
		t.Fatal(err)
	}
	if claimed.Status != schema.StatusClaimed || claimed.ClaimedAt.IsZero() {
		t.Errorf("ticket 03 status=%s claimed_at=%v, want claimed with a claim time", claimed.Status, claimed.ClaimedAt)
	}
	if got := servertest.ReadMeta(t, f.h, f.id)["design_ticket"]; got != "03" {
		t.Errorf("meta design_ticket = %v, want 03", got)
	}
}
