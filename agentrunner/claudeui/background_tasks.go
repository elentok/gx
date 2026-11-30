package claudeui

import (
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/backgroundtask"
)

// BackgroundTasks returns a Runner.BackgroundTasks probe that reads the
// Claude transcript under home through the shared backgroundtask reading. cwd
// is where the session was launched; with an empty or wrong one the transcript
// is still found by session id. A Codex session has no such transcript, so it
// never gates. A read error counts as no task running.
func BackgroundTasks(home string, now func() time.Time) func(s agentrunner.Session, cwd string) bool {
	rd := &backgroundtask.Reader{Home: home, Now: now}
	return func(s agentrunner.Session, cwd string) bool {
		return rd.ReadIn(s.SessionID, cwd, backgroundtask.PidUnknown).Live
	}
}
