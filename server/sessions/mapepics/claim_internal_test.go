package mapepics

import (
	"testing"

	"github.com/elentok/gx/tickets"
)

func mapTicket(id string, n int, status string, blockedBy ...string) tickets.Ticket {
	return tickets.Ticket{Number: n, Identifier: id, Status: status, BlockedBy: blockedBy}
}

func TestNextDesignTicket(t *testing.T) {
	t.Parallel()
	waiting := mapTicket("02", 2, "open")
	waiting.Body = "## Question\n\nq\n\n## Waiting for the Person\n\nrun it\n"
	base := []tickets.Ticket{
		mapTicket("01", 1, "done"),
		waiting,
		mapTicket("03", 3, "open", "05"),
		mapTicket("04", 4, "claimed"),
		mapTicket("05", 5, "open"),
		mapTicket("06", 6, "open"),
	}
	live04 := ClaimHolders{IDs: map[string]bool{"04": true}}
	for name, tc := range map[string]struct {
		prev string
		held ClaimHolders
		want string
	}{
		"first open unblocked ticket": {"", live04, "05"},
		"prev still claimed":          {"04", ClaimHolders{}, "04"},
		"prev closed since":           {"01", live04, "05"},
		"prev not claimed":            {"06", live04, "05"},
		// The session that claimed 04 exited: its claim goes before any open ticket.
		"exited holder is reclaimed": {"", ClaimHolders{}, "04"},
		"live holder is skipped":     {"04", live04, "05"},
		"live design holds all":      {"", ClaimHolders{All: true}, "05"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := tickets.Epic{IsMap: true, Tickets: base}
			got, ok := nextDesignTicket(e, tc.prev, tc.held)
			if !ok || got.Identifier != tc.want {
				t.Errorf("next = %q, %v; want %q", got.Identifier, ok, tc.want)
			}
		})
	}
	t.Run("none ready", func(t *testing.T) {
		t.Parallel()
		e := tickets.Epic{IsMap: true, Tickets: []tickets.Ticket{mapTicket("01", 1, "done"), mapTicket("02", 2, "claimed")}}
		if got, ok := nextDesignTicket(e, "", ClaimHolders{All: true}); ok {
			t.Errorf("next = %q, want none", got.Identifier)
		}
	})
}

// A stale claim waiting for the Person's probe output is left for the run's
// own detection, like an open one.
func TestNextDesignTicket_StaleClaimWaitingForThePersonIsSkipped(t *testing.T) {
	t.Parallel()
	waiting := mapTicket("01", 1, "claimed")
	waiting.Body = "## Waiting for the Person\n\nrun it\n"
	e := tickets.Epic{IsMap: true, Tickets: []tickets.Ticket{waiting, mapTicket("02", 2, "claimed"), mapTicket("03", 3, "open")}}
	got, ok := nextDesignTicket(e, "", ClaimHolders{})
	if !ok || got.Identifier != "02" {
		t.Errorf("next = %q, %v; want 02", got.Identifier, ok)
	}
}

func TestResolvesTickets(t *testing.T) {
	t.Parallel()
	charted := "## Destination\n\nA place.\n"
	for name, tc := range map[string]struct {
		epic tickets.Epic
		want bool
	}{
		"charted map":       {tickets.Epic{IsMap: true, Body: charted, DesignStep: "resolve-tickets"}, true},
		"after the spec":    {tickets.Epic{IsMap: true, Body: charted, DesignStep: "review"}, true},
		"no Destination":    {tickets.Epic{IsMap: true, Body: "## Initial prompt\n\nidea\n"}, false},
		"empty Destination": {tickets.Epic{IsMap: true, Body: "## Destination\n\n"}, false},
		"unconfirmed":       {tickets.Epic{IsMap: true, Body: charted, DestinationUnconfirmed: true}, false},
		"past Branch":       {tickets.Epic{IsMap: true, Body: charted, DesignStep: "branch"}, false},
		"done":              {tickets.Epic{IsMap: true, Body: charted, DesignStep: "done"}, false},
		"not a map":         {tickets.Epic{Body: charted}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := resolvesTickets(tc.epic); got != tc.want {
				t.Errorf("resolvesTickets = %v, want %v", got, tc.want)
			}
		})
	}
}
