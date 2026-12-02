package nativerunner

import (
	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
)

var _ agentrunner.TurnErrorReader = (*Headless)(nil)

// TurnError returns the API error that ended s's latest finished turn.
func (h *Headless) TurnError(s agentrunner.Session) (claudeauth.AgentError, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	ss, err := h.live(s)
	if err != nil {
		return claudeauth.AgentError{}, false, err
	}
	e, ok := ss.track.errs.TurnError()
	return e, ok, nil
}
