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
// and again, so the keys are saved.
func (l *Login) ReportAgentError(e claudeauth.AgentError) (fresh bool) {
	if !e.LoginError() || !l.remember(e.Key) {
		return false
	}
	l.save()
	l.Trigger("agent error")
	return true
}

// remember records key, and reports false when it did not: the login is not
// watched, or the key is already known. It does not take probing, which a check
// holds while its programs run.
func (l *Login) remember(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stopped || l.status.State == StateNotApplicable || slices.Contains(l.seen, key) {
		return false
	}
	l.seen = append(l.seen, key)
	l.seen = l.seen[max(0, len(l.seen)-maxSeen):]
	return true
}
