package claudeauth

import "time"

// LoginHold is a queue agent waiting in place for the Claude login: the error
// it showed and when the wait began.
type LoginHold struct {
	Error  string
	Code   string
	Status int
	Since  time.Time
}
