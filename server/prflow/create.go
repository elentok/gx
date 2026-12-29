package prflow

import (
	"fmt"
	"net/http"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// CreateHost is what the Create PR route needs beyond Open.
type CreateHost interface {
	OpenHost
	// Epic is the loaded epic, false when the project or epic is unknown.
	Epic(project, epic string) (tickets.Epic, bool)
	// EpicState is the state the Epics page would show for the epic now.
	EpicState(root queue.RootRef, e tickets.Epic) wire.EpicState
	// Queue is the queue a Person's write queues the epic in.
	Queue() *queue.Queue
	// DeliveryIsPR is false for a project that merges locally.
	DeliveryIsPR(project string) bool
}

// Routes lists the Create PR, Attach PR, Try again, Mark as merged and Stop
// opening PR writes, each with its web variant. The getters are called per request, so a route can
// be listed before the server has its handler.
func Routes(create, attach, tryAgain, markMerged, stopOpening func() func(wire.QueueRequest) (wire.QueueResult, error)) []wire.Route {
	write := func(pattern string, do func() func(wire.QueueRequest) (wire.QueueResult, error)) wire.Route {
		return wire.Route{
			Pattern:    pattern,
			Web:        wire.WebWrite,
			Handler:    func(w http.ResponseWriter, r *http.Request) { queue.Handler(do())(w, r) },
			WebHandler: func(w http.ResponseWriter, r *http.Request) { queue.HandlerWeb(do())(w, r) },
		}
	}
	stop := write("POST /v1/epics/stop-opening-pr", stopOpening)
	stop.WebHandler = heldInFixture(stop.WebHandler)
	return []wire.Route{
		write("POST /v1/epics/create-pr", create),
		write("POST /v1/epics/attach-pr", attach),
		write("POST /v1/epics/try-again", tryAgain),
		write("POST /v1/epics/mark-merged", markMerged),
		stop,
	}
}

// Create is the manual PR trigger for an epic address: it runs Open once. A gh
// or push failure comes back as the stored reason, never as a pause.
func Create(h CreateHost, req wire.QueueRequest) (wire.QueueResult, error) {
	project, epic, ok := tickets.ParseEpicAddress(req.Address)
	if !ok {
		return queue.Refusal(wire.ReasonInvalidAddress, req.Address+" is not an epic address (want project:epic)"), nil
	}
	root := queue.RootRef{Project: project, Epic: epic}
	e, ok := h.Epic(project, epic)
	if refused := epicRefusal(root, e, ok); refused != nil {
		return *refused, nil
	}
	if !complete(e) {
		return queue.Refusal(wire.ReasonNotComplete, root.String()+" is not complete"), nil
	}
	if shown := wire.EpicState(req.State); shown != "" {
		if now := h.EpicState(root, e); shown != now {
			return queue.Refusal(wire.ReasonStale, fmt.Sprintf("%s is %s now, the page showed %s", root, now, shown)), nil
		}
	}
	if !h.DeliveryIsPR(project) {
		return queue.Refusal(wire.ReasonMergeProject, root.String()+" has no PR to create: project "+project+" merges locally"), nil
	}
	if r := queue.FrontRefusal(h.Queue(), root); r != nil {
		return *r, nil
	}
	out, refused, err := openAtFront(h, root)
	switch {
	case err != nil:
		return wire.QueueResult{}, err
	case refused != nil:
		return *refused, nil
	case out == OutcomeBlocked:
		return queue.Refusal(wire.ReasonPROpenFailed, h.Reasons().Reason(root)), nil
	case out == OutcomeSkipped:
		// An attempt this one waited for may have opened the PR, which is what
		// the person asked for, so it is no refusal.
		if now, ok := h.Epic(project, epic); ok && !now.MergedAt.IsZero() {
			return wire.QueueResult{State: string(OutcomeMerged)}, nil
		} else if ok && now.PRNumber != 0 {
			return wire.QueueResult{State: string(OutcomeOpened)}, nil
		}
		return queue.Refusal(wire.ReasonNotComplete, root.String()+" is not ready for a PR"), nil
	}
	return wire.QueueResult{State: string(out)}, nil
}

// openAtFront runs Open for root. When that leaves a pr-text ticket to run, the
// epic goes first in the queue, so the text is written next. Callers check
// queue.FrontRefusal before they change anything.
func openAtFront(h CreateHost, root queue.RootRef) (Outcome, *wire.QueueResult, error) {
	out, err := Open(h, root)
	if err != nil || out != OutcomeWriting {
		return out, nil, err
	}
	res, err := queue.AddFront(h.Queue(), root)
	if err != nil || !res.Refused {
		return out, nil, err
	}
	return out, &res, nil
}

// OpenOrClaimed reports a ticket of typ that is open or claimed, by its stored
// status.
func OpenOrClaimed(t tickets.Ticket, typ schema.TicketType) bool {
	return t.Type == string(typ) && (t.Status == string(schema.StatusOpen) || t.Status == string(schema.StatusClaimed))
}

// complete is openGate's ticket rule: every ticket but pr-text ones is done or
// cancelled, and at least one is.
func complete(e tickets.Epic) bool {
	real := 0
	for _, t := range e.Tickets {
		if t.Type == string(schema.TypePRText) {
			continue
		}
		if t.Status != string(schema.StatusDone) && t.Status != string(schema.StatusCancelled) {
			return false
		}
		real++
	}
	return real > 0
}
