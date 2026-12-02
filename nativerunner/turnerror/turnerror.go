// Package turnerror folds the stream-json lines of a headless claude into the
// API error that ended its latest turn. It is apart from nativerunner, whose
// tracker embeds it, to keep that package within its size limits.
package turnerror

import (
	"cmp"
	"encoding/json"

	"github.com/elentok/gx/claudeauth"
)

// Line holds the stream-json fields of a failed reply and of its result.
type Line struct {
	Error           json.RawMessage `json:"error"`
	APIErrorStatus  int             `json:"api_error_status"`
	APIError        string          `json:"api_error"`
	APIErrorCamel   string          `json:"apiError"`
	IsError         bool            `json:"is_error"`
	ParentToolUseID *string         `json:"parent_tool_use_id"`
}

func (l Line) code() string { return cmp.Or(l.APIError, l.APIErrorCamel) }

// Tracker is the zero-value-ready fold.
type Tracker struct {
	// reply is the open turn's failing reply, turn the error the latest result
	// ended with.
	reply, turn *claudeauth.AgentError
}

// NewTurn forgets the earlier turn's failing reply.
func (t *Tracker) NewTurn() { t.reply = nil }

// Reply keeps the error of the main agent's newest reply. A subagent's line (it
// has a parent tool use) says nothing about the turn.
func (t *Tracker) Reply(uuid string, l Line) {
	if l.ParentToolUseID != nil {
		return
	}
	var name string
	// Claude's other events may carry an object under `error`, so Line keeps it
	// raw and a non-string is no error.
	if json.Unmarshal(l.Error, &name) != nil || name == "" {
		t.reply = nil
		return
	}
	t.reply = &claudeauth.AgentError{Key: uuid, Name: name, Code: l.code(), Status: l.APIErrorStatus}
}

// Result settles the turn's error. The key is the failing reply's, so a replay
// of out.jsonl after a reattach names the same error again.
func (t *Tracker) Result(uuid string, l Line) {
	t.turn = nil
	switch {
	case !l.IsError:
	case t.reply != nil:
		t.turn = t.reply
	default:
		t.turn = &claudeauth.AgentError{Key: uuid, Code: l.code(), Status: l.APIErrorStatus}
	}
	t.reply = nil
}

// TurnError returns the error the latest result ended with.
func (t *Tracker) TurnError() (claudeauth.AgentError, bool) {
	if t.turn == nil {
		return claudeauth.AgentError{}, false
	}
	return *t.turn, true
}
