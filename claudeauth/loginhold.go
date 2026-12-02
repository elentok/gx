package claudeauth

import "time"

// LoginHold is a queue agent waiting in place for the Claude login: the error
// it showed and when the current wait began, in real time.
type LoginHold struct {
	Error  string
	Code   string
	Status int
	Since  time.Time
	// Working is set while the agent runs the turn of a "continue": the hold is
	// not over, but the agent is not waiting.
	Working bool
}
