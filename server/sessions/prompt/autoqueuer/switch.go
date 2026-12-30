package autoqueuer

import (
	"fmt"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
)

// SetAutoQueue flips a Design session's auto-queue switch. Turning it on over a
// ready map starts the countdown; turning it off cancels a running one.
func (q *AutoQueuer) SetAutoQueue(req wire.AutoQueueRequest) (wire.SessionResult, error) {
	dir, meta, res, err := q.sessions.SessionDir(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	if !meta.IsDesign() {
		return sessions.Refusal(wire.ReasonSessionNotDesign, fmt.Sprintf("session %s is not a design session", req.ID)), nil
	}
	var info wire.SessionInfo
	if err := q.sessions.UpdateSessionMeta(dir, req.ID, func(m *sessions.Meta) bool {
		m.AutoQueue = req.On
		info = m.Info()
		return true
	}); err != nil {
		return wire.SessionResult{}, err
	}
	if req.On {
		q.startAutoQueue(req.ID, meta.Ticket)
	} else {
		q.CancelAutoQueue(req.ID, "Auto-queue switched off")
	}
	q.events.Publish(wire.EventSessionChanged, req.ID)
	if at := q.AutoQueueDeadline(req.ID); !at.IsZero() {
		info.AutoQueueAt = &at
	}
	return wire.SessionResult{Session: &info}, nil
}

// CancelAutoQueueRoute is the cancel route: it stops a running countdown and is
// a no-op with none. It leaves the auto-advance countdown alone.
func (q *AutoQueuer) CancelAutoQueueRoute(req wire.SessionRequest) (wire.SessionResult, error) {
	_, meta, res, err := q.sessions.SessionDir(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	q.CancelAutoQueue(req.ID, "Auto-queue cancelled")
	info := meta.Info()
	if at := q.AutoQueueDeadline(req.ID); !at.IsZero() {
		info.AutoQueueAt = &at
	}
	return wire.SessionResult{Session: &info}, nil
}
