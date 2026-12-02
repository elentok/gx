package supervise

import (
	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/deps"
)

// TurnLoginError is the login error that ended the Claude agent's latest turn.
// sessionID names the transcript when the session no longer answers Status, as
// a died one does not.
func TurnLoginError(d deps.Deps, p LaunchParams, sessionID string) (claudeauth.AgentError, bool) {
	if p.Agent != agent.AgentClaude {
		return claudeauth.AgentError{}, false
	}
	s := p.SessionOrDefault()
	var e claudeauth.AgentError
	var ok bool
	var err error
	if r, has := d.Runner.(agentrunner.TurnErrorReader); has {
		e, ok, err = r.TurnError(s)
	} else if d.ReadTurnError != nil {
		if status, statusErr := d.Runner.Status(s); statusErr == nil && status.SessionID != "" {
			sessionID = status.SessionID
		}
		if sessionID != "" {
			e, ok, err = d.ReadTurnError(p.SessionCwd, sessionID)
		}
	}
	if err != nil || !ok || !e.LoginError() {
		return claudeauth.AgentError{}, false
	}
	return e, true
}

// ReportLoginError tells the Claude login about TurnLoginError. The login acts
// on each error once, so every wait may report the same one. The run goes on.
func ReportLoginError(d deps.Deps, p LaunchParams, sessionID string) {
	if d.ClaudeLogin == nil {
		return
	}
	if e, ok := TurnLoginError(d, p, sessionID); ok {
		d.ClaudeLogin.ReportAgentError(e)
	}
}
