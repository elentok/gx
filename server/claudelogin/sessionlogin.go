package claudelogin

import "github.com/elentok/gx/claudeauth"

// SessionLogin is the Login as the sessions Manager sees it. It carries the
// report that returns its end, which is a function rather than a Login method
// to keep Login under its method limit.
type SessionLogin struct{ *Login }

// ReportAgentErrorDone is the package function of that name.
func (s SessionLogin) ReportAgentErrorDone(e claudeauth.AgentError) (bool, <-chan struct{}) {
	return ReportAgentErrorDone(s.Login, e)
}
