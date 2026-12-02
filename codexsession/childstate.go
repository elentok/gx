package codexsession

import (
	"encoding/json"
	"os"
	"time"

	"github.com/elentok/gx/transcript"
)

// ChildTurn is what the last turn event of a Codex child's own lines says.
type ChildTurn string

const (
	// ChildTurnUnknown: no turn event, or no rollout.
	ChildTurnUnknown ChildTurn = ""
	ChildTurnRunning ChildTurn = "running"
	ChildTurnEnded   ChildTurn = "ended"
	ChildTurnStopped ChildTurn = "stopped"
)

// ChildState is a Codex child's state, read from its own rollout: the parent's
// record ends once, while a follow-up task reopens a finished child.
type ChildState struct {
	Turn ChildTurn
	// EndedAt is zero unless the turn ended or was stopped.
	EndedAt time.Time
	// LastCallAt is when the child made its newest tool call; zero when none.
	LastCallAt time.Time
}

// ReadChildState reads the lines from the first one whose ordinal is at least
// startOrdinal. It reads no failed-turn shape: no real run has produced one.
func ReadChildState(path string, startOrdinal int) (ChildState, error) {
	var out ChildState
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return out, err
	}
	defer f.Close()

	gate := newChildGate(startOrdinal)
	err = transcript.ForEachLine(f, func(raw []byte) {
		var line chatRolloutLine
		if json.Unmarshal(raw, &line) != nil || !gate.admit(line.Ordinal) {
			return
		}
		ts, _ := parseRolloutTime(line.Timestamp)
		p := line.Payload
		switch {
		case line.Type == "response_item" && (p.Type == "function_call" || p.Type == "custom_tool_call"):
			out.LastCallAt = ts
		case line.Type != "event_msg":
		case p.Type == "task_started":
			out.Turn, out.EndedAt = ChildTurnRunning, time.Time{}
		case p.Type == "task_complete":
			out.Turn, out.EndedAt = ChildTurnEnded, ts
		case p.Type == "turn_aborted" && p.Reason == "interrupted":
			out.Turn, out.EndedAt = ChildTurnStopped, ts
		}
	})
	return out, err
}
