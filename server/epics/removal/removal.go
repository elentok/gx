// Package removal holds what a Person's removal of an epic means for its read
// models, so a new rule has one place to go.
package removal

import (
	"slices"

	"github.com/elentok/gx/server/epics/prstate"
	"github.com/elentok/gx/server/epics/stoplist"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/stopping"
	"github.com/elentok/gx/tickets"
)

// Info is the removal of one epic root.
type Info struct {
	// Removed is never true for a merged epic.
	Removed bool
	// Stopping are the tickets still running on the removed epic.
	Stopping []stopping.StoppingTicket
}

// InfoOf is the removal of e, the epic at root.
func InfoOf(q stoplist.Queue, runs stoplist.Runs, root queue.RootRef, e tickets.Epic) Info {
	return Info{
		Removed:  e.MergedAt.IsZero() && q.Removed(root),
		Stopping: stoplist.Tickets(q, runs, root, e),
	}
}

// DecorateStopping sets the removal fields of a list row. It runs before the
// card is decorated, as a stopping epic is never Ready to queue, also while its
// ticket launches.
func DecorateStopping(row *wire.EpicListRow, info Info) {
	row.Removed, row.Stopping = info.Removed, info.Stopping
	if len(info.Stopping) > 0 && row.State == wire.EpicListReady {
		row.State = wire.EpicListRunning
	}
}

// Decorate words a removed row and offers to queue it again. It runs last: its
// words win over the PR and rebase ones, and Queue follows the other actions.
// A stopping epic offers Queue on its epic page only.
func Decorate(row *wire.EpicListRow, info Info) {
	if w := prstate.RemovedWords(info.Removed, row.State); w != "" {
		row.StatusWords = w
	}
	if info.Removed && len(info.Stopping) == 0 && row.Queueable && !slices.ContainsFunc(row.Actions, func(a wire.CardAction) bool { return a.Kind == wire.CardActionQueue }) {
		row.Actions = append(row.Actions, wire.CardAction{Kind: wire.CardActionQueue, Label: "Queue"})
	}
}
