package prompt

import (
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
)

// PersonInput is the watch's step on a person typing into the terminal. It
// stops a running countdown or a login wait, resets the auto-send count and,
// with neither to stop, clears a derived Continue (the run-end Continue stays
// raised). The returned function is the meta update for the watch to apply.
func (p *turnSettler) PersonInput(id string) func(m *sessions.Meta) bool {
	stopped := p.CancelAutoAdvance(id, "Auto-advance stopped: you typed")
	return func(m *sessions.Meta) bool {
		waited := m.AutoAdvanceWaiting
		changed := waited || m.AutoSends != 0
		m.AutoSends, m.AutoAdvanceWaiting = 0, false
		if stopped || waited || m.Actionable.GxRaised {
			return changed
		}
		changed = changed || m.Actionable.Reason != ""
		m.Actionable = wire.SessionActionable{}
		return changed
	}
}
