package deps

import (
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/transcript"
)

// LoginReporter is the Claude login as a run sees it: where an agent's error
// goes, and what a held agent waits on.
type LoginReporter interface {
	ReportAgentError(claudeauth.AgentError) bool
	// Snapshot is the login state now.
	Snapshot() claudeauth.Snapshot
	// Changed is closed at the next change of that state; call it again after.
	Changed() <-chan struct{}
	// Done is closed when the login stops, as the server does.
	Done() <-chan struct{}
	// Now is the time on the login clock.
	Now() time.Time
	// After is closed once d has passed on the login clock; the func drops the
	// wait.
	After(d time.Duration) (<-chan struct{}, func())
	// RetryDelays are the waits before each "continue" sent to an agent that
	// still fails while the login works.
	RetryDelays() []time.Duration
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
