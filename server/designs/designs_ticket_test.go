package designs_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/tickets/schema"
)

// startChartedDesign is startDesignsIn on a charted map at resolve-tickets
// whose ticket 01 is done, 02 waits on 03, and 03 is ready.
func startChartedDesign(t *testing.T) designsFixture {
	t.Helper()
	store := t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", "map", "01", "first", servertest.TicketOpts{Type: "grilling", Status: "done"})
	servertest.WriteTicketWith(t, store, "proj", "map", "02", "second", servertest.TicketOpts{Type: "grilling", BlockedBy: []string{"03"}})
	servertest.WriteTicketWith(t, store, "proj", "map", "03", "third", servertest.TicketOpts{Type: "grilling"})
	md := "---\nkind: map\ndesign_step: resolve-tickets\n---\n\n## Destination\n\nA place.\n"
	if err := os.WriteFile(filepath.Join(store, "proj", "map", "ticket.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	return startDesignsIn(t, store)
}

func mapTicket(t *testing.T, f designsFixture, file string) schema.Ticket {
	t.Helper()
	tk, err := schema.ParseTicket(filepath.Join(f.h.TicketStore, "proj", "map", "issues", file))
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

// With no ticket chosen, Open claims the next ready map ticket and starts the
// first run on its address, as Continue does.
func TestDesignsOpen_ClaimsTheNextMapTicket(t *testing.T) {
	t.Parallel()
	f := startChartedDesign(t)
	res := f.open(t, "proj:map", false)
	if res.Refused || res.Session == nil {
		t.Fatalf("open = %+v", res)
	}
	meta := readMeta(t, f.h, res.Session.ID)
	if p := meta["first_prompt"]; p != "/gx-design proj:map/03" {
		t.Errorf("first prompt = %v, want /gx-design proj:map/03", p)
	}
	if got := meta["design_ticket"]; got != "03" {
		t.Errorf("meta design_ticket = %v, want 03", got)
	}
	if tk := mapTicket(t, f, "03-third.md"); tk.Status != schema.StatusClaimed || tk.ClaimedAt.IsZero() {
		t.Errorf("ticket 03 status=%s claimed_at=%v, want claimed with a claim time", tk.Status, tk.ClaimedAt)
	}
}

// New over a live session whose ticket is still claimed hands that ticket to
// the new session rather than claiming another.
func TestDesignsOpen_NewHandsOverTheStillClaimedTicket(t *testing.T) {
	t.Parallel()
	f := startChartedDesign(t)
	old := f.open(t, "proj:map", false).Session
	waitForHolder(t, filepath.Join(f.h.SessionsDir, old.ID))
	res := f.open(t, "proj:map", true)
	if res.Refused || res.Session == nil || res.Session.ID == old.ID {
		t.Fatalf("new = %+v, old %s", res, old.ID)
	}
	if p := readMeta(t, f.h, res.Session.ID)["first_prompt"]; p != "/gx-design proj:map/03" {
		t.Errorf("first prompt = %v, want /gx-design proj:map/03", p)
	}
}

// A chosen ticket address is typed as given, and nothing is claimed for it.
func TestDesignsOpen_ChosenTicketIsNotClaimed(t *testing.T) {
	t.Parallel()
	f := startChartedDesign(t)
	res := f.open(t, "proj:map/02", false)
	if res.Refused || res.Session == nil {
		t.Fatalf("open = %+v", res)
	}
	if p := readMeta(t, f.h, res.Session.ID)["first_prompt"]; p != "/gx-design proj:map/02" {
		t.Errorf("first prompt = %v, want /gx-design proj:map/02", p)
	}
	if tk := mapTicket(t, f, "03-third.md"); tk.Status != schema.StatusOpen {
		t.Errorf("ticket 03 status = %s, want open", tk.Status)
	}
}

// A ticket left claimed by a session that has exited goes to the next Open
// before any open ticket, so the Design does not stall on it.
func TestDesignsOpen_ReclaimsTheTicketOfAnExitedSession(t *testing.T) {
	t.Parallel()
	f := startChartedDesign(t)
	old := f.open(t, "proj:map", false).Session
	waitForHolder(t, filepath.Join(f.h.SessionsDir, old.ID))
	f.stop(t, old.ID)
	res := f.open(t, "proj:map", false)
	if res.Refused || res.Session == nil || res.Session.ID == old.ID {
		t.Fatalf("open = %+v, old %s", res, old.ID)
	}
	if p := readMeta(t, f.h, res.Session.ID)["first_prompt"]; p != "/gx-design proj:map/03" {
		t.Errorf("first prompt = %v, want /gx-design proj:map/03", p)
	}
}

// A claim with no session at all (saving the session failed after the pick)
// is not stuck: the next Open takes it before the open ticket.
func TestDesignsOpen_ReclaimsAClaimWithNoSession(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", "map", "01", "first", servertest.TicketOpts{Type: "grilling", Status: "open"})
	servertest.WriteTicketWith(t, store, "proj", "map", "02", "second", servertest.TicketOpts{Type: "grilling", Status: "claimed"})
	md := "---\nkind: map\ndesign_step: resolve-tickets\n---\n\n## Destination\n\nA place.\n"
	if err := os.WriteFile(filepath.Join(store, "proj", "map", "ticket.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	f := startDesignsIn(t, store)
	res := f.open(t, "proj:map", false)
	if res.Refused || res.Session == nil {
		t.Fatalf("open = %+v", res)
	}
	if p := readMeta(t, f.h, res.Session.ID)["first_prompt"]; p != "/gx-design proj:map/02" {
		t.Errorf("first prompt = %v, want /gx-design proj:map/02", p)
	}
	if tk := mapTicket(t, f, "01-first.md"); tk.Status != schema.StatusOpen {
		t.Errorf("ticket 01 status = %s, want open", tk.Status)
	}
}
