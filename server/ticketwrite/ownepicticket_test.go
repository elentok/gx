package ticketwrite_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/tickets"
)

func TestOwnEpicTicket_ReadsOnlyItsEpicFreshFromDisk(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root can list an unreadable directory")
	}
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "epic-b", "01", "sibling", "")
	project := filepath.Join(store, "proj")
	// Search but no read permission: the epic's own files still open, while
	// anything that lists the project to reach its siblings fails.
	if err := os.Chmod(project, 0o300); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(project, 0o755) })
	set := &settings.Holder{}
	set.Store(&settings.Settings{})
	w := ticketwrite.New(ticketwrite.Deps{Projects: projects.NewRegistry(
		func() projects.Env { return projects.Env{TicketStore: store} }, slog.Default(), nil, set, nil, nil, nil)})
	addr := tickets.Address{Project: "proj", Epic: "epic-a", ID: "01"}
	if _, _, ok := w.FreshTicket(addr); ok {
		t.Fatal("FreshTicket loaded an unlistable project, so this test observes nothing")
	}

	for _, agent := range []string{"codex", "claude"} {
		servertest.WriteTicketWith(t, store, "proj", "epic-a", "01", "first", servertest.TicketOpts{Agent: agent})
		got, ok := w.OwnEpicTicket(addr)
		if !ok || got.Agent != agent {
			t.Errorf("OwnEpicTicket = agent %q, %v; want %q", got.Agent, ok, agent)
		}
	}
	addr.ID = "99"
	if _, ok := w.OwnEpicTicket(addr); ok {
		t.Error("OwnEpicTicket found a ticket that does not exist")
	}
}
