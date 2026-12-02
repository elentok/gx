package designs_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets/ticketspec"
)

func TestDraftProgressStep_PublishesTheMapOnlyOnAChange(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "map", "01", "first", "")
	if err := os.WriteFile(filepath.Join(store, "proj", "map", "ticket.md"), []byte("---\nkind: map\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := startDesignsIn(t, store)
	ping := func() {
		t.Helper()
		if err := f.h.Client.Tickets.Changed(f.ctx, "proj:map"); err != nil {
			t.Fatal(err)
		}
	}
	// Shorter than the fixture's context, so a missing event fails here.
	ctx, cancel := context.WithTimeout(f.ctx, 10*time.Second)
	defer cancel()

	// A map first seen is not a change.
	ping()
	dir := filepath.Join(store, "proj", "map", ticketspec.DraftsDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	progress := ticketspec.ProgressPath(filepath.Join(dir, ticketspec.DraftManifestName))
	if err := os.WriteFile(progress, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ping()
	servertest.WaitForEvent(ctx, t, f.evs, wire.EventTicketChanged, "proj:map")

	// Only a ping after the unchanged one can publish the new ticket, so its
	// event marks the end of what the unchanged ping published.
	ping()
	servertest.WriteTicket(t, store, "proj", "marker", "01", "first", "")
	ping()
	for {
		select {
		case ev, open := <-f.evs:
			if !open {
				t.Fatal("event stream ended before the proj:other event")
			}
			if ev.Type != wire.EventTicketChanged {
				continue
			}
			switch ev.Address {
			case "proj:map":
				t.Fatal("a ping with no change published proj:map")
			case "proj:marker/01":
				return
			}
		case <-ctx.Done():
			t.Fatalf("no proj:marker/01 event: %v", ctx.Err())
		}
	}
}
