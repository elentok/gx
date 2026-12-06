package tuiclaude

import (
	"encoding/json"
	"os"

	. "github.com/elentok/gx/testutil/agentfake"
)

// logPrompt appends one {"cwd","text"} line to the prompt log, if there is one.
func (o tuiOptions) logPrompt(cwd, text string) error {
	if o.promptLog == "" || text == "" {
		return nil
	}
	line, err := json.Marshal(map[string]string{"cwd": cwd, "text": text})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(o.promptLog, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}

// refuses reports whether the pending rate-limited ticket refuses its next
// prompt: the refuse file exists.
func (o tuiOptions) refuses(w *PendingWork) bool {
	return o.refuseFile != "" && fileExists(o.refuseFile) && w.Cfg.Behaviour[w.Address] == BehaviourRateLimit
}
