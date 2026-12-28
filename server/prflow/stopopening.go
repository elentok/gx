package prflow

import (
	"fmt"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

// StopOpening ends an Opening PR epic: the log entry makes the finished text
// stale, so the epic awaits Create PR again. Nothing else is stored.
func StopOpening(h CreateHost, req wire.QueueRequest) (wire.QueueResult, error) {
	project, epic, ok := tickets.ParseEpicAddress(req.Address)
	if !ok {
		return queue.Refusal(wire.ReasonInvalidAddress, req.Address+" is not an epic address (want project:epic)"), nil
	}
	root := queue.RootRef{Project: project, Epic: epic}
	e, ok := h.Epic(project, epic)
	if !ok || len(e.Tickets) == 0 {
		return queue.Refusal(wire.ReasonUnknownTicket, "no epic "+root.String()), nil
	}
	now := h.EpicState(root, e)
	if shown := wire.EpicState(req.State); shown != "" && shown != now {
		return queue.Refusal(wire.ReasonStale, fmt.Sprintf("%s is %s now, the page showed %s", root, now, shown)), nil
	}
	switch {
	case e.PRNumber != 0:
		return queue.Refusal(wire.ReasonHasPR, fmt.Sprintf("%s already has PR #%d", root, e.PRNumber)), nil
	case now != wire.EpicStateOpeningPR:
		return queue.Refusal(wire.ReasonNotOpeningPR, root.String()+" is not opening a PR"), nil
	}
	if err := Append(e.Path, Entry{Kind: KindPRStopped}); err != nil {
		return wire.QueueResult{}, err
	}
	h.Reasons().set(root, "")
	return wire.QueueResult{}, h.Changed(root)
}
