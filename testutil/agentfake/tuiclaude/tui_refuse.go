package tuiclaude

import (
	. "github.com/elentok/gx/testutil/agentfake"
)

// logPrompt appends one {"cwd","text","session"} line to the prompt log, if there is one.
func (o tuiOptions) logPrompt(cwd, text string) error {
	if o.promptLog == "" || text == "" {
		return nil
	}
	return AppendPrompt(o.promptLog, PromptRecord{Cwd: cwd, Text: text, Session: o.sessionID})
}

// refuses reports whether the pending rate-limited ticket refuses its next
// prompt: the refuse file exists.
func (o tuiOptions) refuses(w *PendingWork) bool {
	return o.refuseFile != "" && fileExists(o.refuseFile) && w.Cfg.Behaviour[w.Address] == BehaviourRateLimit
}
