package sessions

import (
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/sessions/alerting"
	"github.com/elentok/gx/server/sessions/claudegate"
	"github.com/elentok/gx/transcript"
)

// ClaudeLogin is the Claude login as the Manager uses it: its state, and the
// report of an error a turn ended with. The report returns a channel closed
// when the login's test of that error has ended.
type ClaudeLogin interface {
	claudegate.Login
	ReportAgentErrorDone(claudeauth.AgentError) (fresh bool, done <-chan struct{})
}

// loginState is the watched Claude login, as the session alerts read it.
func loginState(mg *Manager) alerting.LoginState {
	if mg.login == nil {
		return alerting.LoginState{}
	}
	s := mg.login.Snapshot()
	return alerting.LoginState{Applies: s.State != claudeauth.StateNotApplicable, Blocking: s.Blocking}
}

// NoteLoginError reports the API error the session's own latest turn ended
// with, if any. It reads the transcript itself, so no page has to be open. The
// reporter picks the login errors and acts on each once, so repeat calls are
// safe. It is a function to keep the Manager under its method limit.
func NoteLoginError(mg *Manager, dir, id string) {
	if mg.login == nil {
		return
	}
	meta, err := ReadMeta(dir)
	if err != nil || meta.Harness == string(harness.Codex) || !mg.settings.Load().HasChatReader(meta.Harness) {
		return
	}
	path, ok := mg.chat.ClaudeTranscript(id, meta.ChatMeta())
	if !ok {
		return
	}
	e, ok, err := transcript.LastAPIError(path)
	if err != nil {
		mg.log.Warn("read login error", "session", id, "err", err)
		return
	}
	if !ok {
		return
	}
	fresh, done := mg.login.ReportAgentErrorDone(claudeauth.NewAgentError(path, e.UUID, e.Error, e.Code, e.Status, e.Timestamp))
	if fresh {
		mg.Watches.Start(func() { alertLoginError(mg, id, done) })
	}
}

// alertLoginError sends the session's login alert once the test of its error
// has ended. A login that then blocks has its own notice, so the session sends
// none.
func alertLoginError(mg *Manager, id string, done <-chan struct{}) {
	select {
	case <-done:
	case <-mg.Watches.Stop:
		return
	}
	mg.Banners.TriggerLoginAlert(id)
}
