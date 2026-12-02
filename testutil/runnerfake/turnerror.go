package runnerfake

import (
	"sync"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
)

var _ agentrunner.TurnErrorReader = (*Runner)(nil)

// TurnErrors is Runner's agentrunner.TurnErrorReader, its own type to keep
// Runner small. It outlives the session, so a died agent still has its error.
type TurnErrors struct {
	mu      sync.Mutex
	byLabel map[string]claudeauth.AgentError
}

// SetTurnError makes label's turns end with e until set again; a zero e is a
// good turn.
func (t *TurnErrors) SetTurnError(label string, e claudeauth.AgentError) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.byLabel == nil {
		t.byLabel = map[string]claudeauth.AgentError{}
	}
	t.byLabel[label] = e
}

func (t *TurnErrors) TurnError(s agentrunner.Session) (claudeauth.AgentError, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	e := t.byLabel[s.Label]
	return e, e != claudeauth.AgentError{}, nil
}
