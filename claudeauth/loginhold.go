package claudeauth

import "time"

// What LoginHold.ToStart names: the agent gx still has to start.
const (
	ToStartConflict   = "conflict"
	ToStartDeadHolder = "dead-holder"
	ToStartHungPane   = "hung-pane"
)

// LoginHold is a queue agent waiting for the Claude login: in place, with the
// error it showed, or not yet started. Since is when the current wait began, in
// real time.
type LoginHold struct {
	// ToStart is set while no agent has started: the wait is to start one.
	ToStart string `json:"to_start,omitempty"`

	Error  string    `json:"error,omitempty"`
	Code   string    `json:"code,omitempty"`
	Status int       `json:"status,omitempty"`
	Since  time.Time `json:"since"`
	// Working is set while the agent runs the turn of a "continue": the hold is
	// not over, but the agent is not waiting.
	Working bool `json:"working,omitempty"`
	// Session is the held agent's conversation, the way to resume one that did
	// not outlive a gx restart.
	Session string `json:"session,omitempty"`

	// The rest is what a hold needs to go on after a gx restart: the delayed
	// tries spent, the blocking states they have seen, and the login's counters
	// when the turn failed.
	Tries     int    `json:"tries,omitempty"`
	Blocks    uint64 `json:"blocks,omitempty"`
	Releases  uint64 `json:"releases,omitempty"`
	Successes uint64 `json:"successes,omitempty"`
	// Due is when the delayed "continue" being waited for runs, on the login
	// clock; zero with none.
	Due time.Time `json:"due,omitzero"`
}
