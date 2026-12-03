package claudelogin

import (
	"slices"

	"github.com/elentok/gx/claudeauth"
)

// maxSeen is how many error keys are remembered, the newest ones.
const maxSeen = 500

// ReportAgentError takes an error an agent's turn ended with. A login error
// with a new key triggers a check and a test request, without waiting for them,
// and is fresh. An old line that stays last in a transcript is reported again
// and again, so the keys are saved. Nothing is fresh while the login is not
// watched. It does not take probing, which a check holds while its programs run.
func (l *Login) ReportAgentError(e claudeauth.AgentError) (fresh bool) {
	if !e.LoginError() {
		return false
	}
	l.mu.Lock()
	fresh = !l.stopped && l.status.State != StateNotApplicable && !slices.Contains(l.seen, e.Key)
	if fresh {
		l.seen = append(l.seen, e.Key)
		l.seen = l.seen[max(0, len(l.seen)-maxSeen):]
	}
	l.mu.Unlock()
	if !fresh {
		return false
	}
	l.save()
	l.Trigger("agent error")
	return true
}

// Recovered reports whether the login stopped blocking after the error with key
// was seen.
func (l *Login) Recovered(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Contains(l.recovered, key)
}
