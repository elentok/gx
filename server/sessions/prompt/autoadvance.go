package prompt

import (
	"cmp"
	"strings"
	"time"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/sound"
)

// DefaultAutoAdvanceDelay is how long a run-end Continue waits before the
// server sends it.
const DefaultAutoAdvanceDelay = 10 * time.Second

// MaxAutoSends is how many auto-sends in a row the server makes before it
// leaves the Continue for the person.
const MaxAutoSends = 5

// AutoAdvanceDeadline is when the session's countdown ends; zero with none
// running.
func (p *Prompt) AutoAdvanceDeadline(id string) time.Time { return p.autoAdvances.Deadline(id) }

// StartAutoAdvance counts down, then sends the session's Continue action. It
// reports false, starting nothing, when the countdown is off in the server
// config.
func (p *Prompt) StartAutoAdvance(id string) bool {
	delay := cmp.Or(p.cfg.AutoAdvanceDelay, DefaultAutoAdvanceDelay)
	if delay < 0 || (advanceSwitch{p}).designHeld(id) {
		return false
	}
	c := p.autoAdvances.Begin(id, time.Now().Add(delay))
	p.sessions.Watches.Start(func() {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-c.Fire:
		case <-c.Cancel:
			return
		case <-p.sessions.Watches.Stop:
			return
		}
		if !p.autoAdvances.Finish(id, c) {
			return
		}
		p.events.Publish(wire.EventSessionChanged, id)
		advanceSwitch{p}.sendAutoAdvance(id)
	})
	return true
}

// ReleaseAutoAdvance ends the session's running countdown early, as if its
// timer fired, and reports whether one was running. For tests.
func (p *Prompt) ReleaseAutoAdvance(id string) bool { return p.autoAdvances.Release(id) }

// advanceSwitch holds the auto-advance switch's private methods, keeping
// Prompt's own method count down.
type advanceSwitch struct{ *Prompt }

// designHeld reports whether the session is a Design session whose Design is
// held. Holding exits those sessions, so this is the backstop.
func (p advanceSwitch) designHeld(id string) bool {
	if p.held == nil {
		return false
	}
	_, meta, res, err := p.sessions.SessionDir(id)
	if res.Refused || err != nil || !meta.IsDesign() {
		return false
	}
	epic, _, _ := strings.Cut(meta.Ticket, "/")
	return p.held(epic)
}

// CancelAutoAdvance stops the session's countdown, leaving the Continue raised,
// and tells the person why it did not send. It reports whether one was running.
func (p *Prompt) CancelAutoAdvance(id, why string) bool {
	if !p.autoAdvances.Stop(id) {
		return false
	}
	p.events.Publish(wire.EventSessionChanged, id)
	p.sessions.Banners.Trigger(id, sound.Attention, why)
	return true
}

// cancelAutoAdvanceRoute is the cancel route: it stops a running countdown or
// drops a wait for the Claude login, and is a no-op with neither.
func (p advanceSwitch) cancelAutoAdvanceRoute(req wire.SessionRequest) (wire.SessionResult, error) {
	dir, _, res, err := p.sessions.SessionDir(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	var info wire.SessionInfo
	if err := p.sessions.UpdateSessionMeta(dir, req.ID, func(m *sessions.Meta) bool {
		waited := m.AutoAdvanceWaiting
		m.AutoAdvanceWaiting = false
		info = m.Info()
		return waited
	}); err != nil {
		return wire.SessionResult{}, err
	}
	p.CancelAutoAdvance(req.ID, "Auto-advance cancelled")
	return wire.SessionResult{Session: &info}, nil
}

// sendAutoAdvance sends the Continue action if the session still waits on it
// with the switch on. While the Claude login blocks the session it only marks
// it waiting, for SendWaitingAdvances.
func (p advanceSwitch) sendAutoAdvance(id string) {
	dir, meta, res, err := p.sessions.SessionDir(id)
	if res.Refused || err != nil || !meta.CanAutoAdvance() {
		return
	}
	waiting := false
	p.sessions.UpdateSessionMetaOrWarn(dir, id, func(m *sessions.Meta) bool {
		_, blocked := p.sessions.ClaudeStartRefusal(m.Harness)
		waiting = blocked && m.CanAutoAdvance()
		if waiting {
			m.AutoAdvanceWaiting = true
		}
		return waiting
	})
	if waiting {
		return
	}
	if res, err := p.SendSessionAction(wire.SessionRequest{ID: id}, true); err != nil || res.Refused {
		p.log.Info("auto-advance not sent", "session", id, "err", err, "reason", res.Reason)
	}
}

// SendWaitingAdvances sends the step of every session that waited for the
// Claude login and no longer has to. It returns at once.
func SendWaitingAdvances(p *Prompt) {
	p.sessions.Watches.Start(func() {
		metas, err := p.sessions.ListSessionMetas()
		if err != nil {
			p.log.Warn("send waiting advances", "err", err)
			return
		}
		for _, listed := range metas {
			dir, _, res, err := p.sessions.SessionDir(listed.ID)
			if res.Refused || err != nil {
				continue
			}
			// Cleared under the meta lock before the send, so two callers send once.
			send := false
			p.sessions.UpdateSessionMetaOrWarn(dir, listed.ID, func(m *sessions.Meta) bool {
				_, blocked := p.sessions.ClaudeStartRefusal(m.Harness)
				send = m.AutoAdvanceWaiting && !blocked
				if send {
					m.AutoAdvanceWaiting = false
				}
				return send
			})
			if send {
				advanceSwitch{p}.sendAutoAdvance(listed.ID)
			}
		}
	})
}
