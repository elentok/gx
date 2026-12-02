package deps

import (
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/transcript"
)

// LoginReporter is the Claude login's side of an agent's error.
type LoginReporter interface {
	ReportAgentError(claudeauth.AgentError) bool
}

// readTurnError is DefaultDeps' ReadTurnError under home.
func readTurnError(home string) func(cwd, sessionID string) (claudeauth.AgentError, bool, error) {
	return func(cwd, sessionID string) (claudeauth.AgentError, bool, error) {
		path, found := transcriptPath(home, cwd, sessionID)
		if !found {
			return claudeauth.AgentError{}, false, nil
		}
		e, ok, err := transcript.LastAPIError(path)
		if err != nil || !ok {
			return claudeauth.AgentError{}, false, err
		}
		return claudeauth.NewAgentError(path, e.UUID, e.Error, e.Code, e.Status, e.Timestamp), true, nil
	}
}
