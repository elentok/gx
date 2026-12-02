package claudeauth

import "time"

// AgentError is an error an agent's turn ended with.
type AgentError struct {
	// Key tells one error from the next, so a consumer acts on each once.
	Key    string
	Name   string
	Code   string
	Status int
	At     time.Time
}

// NewAgentError takes the values of a transcript's error line. The Key is the
// line's uuid, else the transcript path with the line's time.
func NewAgentError(path, uuid, name, code string, status int, at time.Time) AgentError {
	key := uuid
	if key == "" {
		key = path + "@" + at.UTC().Format(time.RFC3339Nano)
	}
	return AgentError{Key: key, Name: name, Code: code, Status: status, At: at}
}

// LoginError reports whether the error means the login does not work.
func (e AgentError) LoginError() bool { return IsLoginError(e.Name, e.Code, e.Status) }
