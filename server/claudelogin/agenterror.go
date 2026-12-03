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
	fresh, _ = ReportAgentErrorDone(l, e)
	return fresh
}

// ReportAgentErrorDone is Login.ReportAgentError with the end of what it
// started. done is nil unless the error is fresh. It is closed when the check
// and the test request that cover the error have ended: its own, or the running
// one it joined. It is a function to keep Login under its method limit.
func ReportAgentErrorDone(l *Login, e claudeauth.AgentError) (fresh bool, done <-chan struct{}) {
	if !e.LoginError() {
		return false, nil
	}
	l.mu.Lock()
	fresh = !l.stopped && l.status.State != StateNotApplicable && !slices.Contains(l.seen, e.Key)
	if fresh {
		l.seen = append(l.seen, e.Key)
		l.seen = l.seen[max(0, len(l.seen)-maxSeen):]
	}
	l.mu.Unlock()
	if !fresh {
		return false, nil
	}
	l.save()
	l.log.Debug("Claude login test", "reason", "agent error")
	return true, ended(l.join(true))
}

// ended is closed once p and the test request it started or joined have ended;
// at once when none may run.
func ended(p *pass) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		if p == nil {
			return
		}
		<-p.done
		if p.run != nil {
			<-p.run.done
		}
	}()
	return done
}

// Recovered reports whether the login stopped blocking after the error with key
// was seen.
func (l *Login) Recovered(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Contains(l.recovered, key)
}
