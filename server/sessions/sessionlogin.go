package sessions

import (
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/transcript"
)

// loginErrors is the Claude login's side of an agent's error.
type loginErrors interface {
	ReportAgentError(claudeauth.AgentError) bool
}

// NoteLoginError reports the API error the session's own latest turn ended
// with, if any. It reads the transcript itself, so no page has to be open. The
// reporter picks the login errors and acts on each once, so repeat calls are
// safe. It is a function to keep the Manager under its method limit.
func NoteLoginError(mg *Manager, dir, id string) {
	if mg.loginErrors == nil {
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
	if ok {
		mg.loginErrors.ReportAgentError(claudeauth.NewAgentError(path, e.UUID, e.Error, e.Code, e.Status, e.Timestamp))
	}
}
