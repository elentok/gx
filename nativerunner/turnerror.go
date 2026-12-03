package nativerunner

import (
	"path/filepath"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
)

var _ agentrunner.TurnErrorReader = (*Headless)(nil)

// TurnError returns the API error that ended s's latest finished turn.
func (h *Headless) TurnError(s agentrunner.Session) (claudeauth.AgentError, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var track *tracker
	ss, err := h.live(s)
	if err == nil {
		track = &ss.track
	} else if track = h.endedTrack(s); track == nil {
		return claudeauth.AgentError{}, false, err
	}
	e, ok := track.errs.TurnError()
	return e, ok, nil
}

// endedTrack replays the log of an agent that ended with the server down, which
// Reattach gives no session. It is nil for a label with a session, and for a log
// of another launch than s.
func (h *Headless) endedTrack(s agentrunner.Session) *tracker {
	if _, ok := h.sessions[s.Label]; ok {
		return nil
	}
	dir := filepath.Join(h.Root, s.Label)
	meta, err := readMeta(dir)
	if err != nil || meta.SessionID != s.SessionID {
		return nil
	}
	track := &tracker{sessionID: meta.SessionID, answered: map[string]bool{}}
	if _, err := replay(filepath.Join(dir, OutFile), meta.Offset, track); err != nil {
		return nil
	}
	return track
}
