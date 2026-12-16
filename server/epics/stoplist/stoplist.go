// Package stoplist finds the tickets still running on an epic a Person removed.
package stoplist

import (
	"slices"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire/stopping"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// Queue is the removed-epic state the list reads.
type Queue interface {
	Removed(root queue.RootRef) bool
	// Owed lists the tickets owed a relaunch after a restart.
	Owed() []string
}

// Runs says whether the server tracks a run for a ticket address.
type Runs interface{ Has(address string) bool }

// Tickets are the tickets still running on e when a Person removed it, in
// ticket order; non-empty exactly when e is stopping. A ticket runs when the
// server tracks a run for it (an Agent waiting on a question included) or a
// restart owes it a relaunch, and it is not done or cancelled.
func Tickets(q Queue, runs Runs, root queue.RootRef, e tickets.Epic) []stopping.StoppingTicket {
	if !e.MergedAt.IsZero() || !q.Removed(root) {
		return nil
	}
	owed := q.Owed()
	var out []stopping.StoppingTicket
	for _, t := range e.Tickets {
		if t.Status == string(schema.StatusDone) || t.Status == string(schema.StatusCancelled) {
			continue
		}
		addr := root.TicketAddress(t.DisplayNumber())
		if runs.Has(addr) || slices.Contains(owed, addr) {
			out = append(out, stopping.StoppingTicket{Address: addr, Number: t.DisplayNumber(), Title: t.Title})
		}
	}
	return out
}
