package codexsession

import (
	"bytes"
	"encoding/json"
	"slices"
	"time"

	"github.com/elentok/gx/transcript"
)

// Timeline is what one rollout shows about its agent's own work over time.
type Timeline struct {
	// Lines are in time order.
	Lines    []Activity
	Commands []Command
	Requests []Request
	// ToolCalls are the model's calls; Commands are what the shell ones ran.
	ToolCalls []ToolCall
}

// ToolCall is one tool call of the model.
type ToolCall struct {
	ID, Name string
	// Arguments is the call's JSON arguments, empty for a custom tool call.
	Arguments string
	At        time.Time
}

// Activity is one line the agent or the person wrote.
type Activity struct {
	At time.Time
	// AfterWait marks a line whose gap from the one before it was spent waiting
	// for the person.
	AfterWait bool
}

// Command is one finished shell command.
type Command struct {
	Script         string
	Started, Ended time.Time
	Failed         bool
}

type timelineLine struct {
	Timestamp time.Time `json:"timestamp"`
	Type      string    `json:"type"`
	Ordinal   *int      `json:"ordinal"`
	Payload   struct {
		Type        string          `json:"type"`
		Name        string          `json:"name"`
		CallID      string          `json:"call_id"`
		Arguments   string          `json:"arguments"`
		StartedAtMS int64           `json:"started_at_ms"`
		Item        json.RawMessage `json:"item"`
	} `json:"payload"`
}

type timelineItem struct {
	Type     string   `json:"type"`
	Command  []string `json:"command"`
	ExitCode *int     `json:"exit_code"`
}

// ReadTimeline reads the rollout at path, plain or compressed. A forked child's
// copy of its parent's history is left out.
func ReadTimeline(path string) (Timeline, error) {
	meta, err := ReadChildMeta(path)
	if err != nil {
		return Timeline{}, err
	}
	var gate *childGate
	if meta.HistoryStartOrdinal > 0 {
		gate = newChildGate(meta.HistoryStartOrdinal)
	}
	f, err := OpenRollout(path)
	if err != nil {
		return Timeline{}, err
	}
	defer f.Close()

	var t Timeline
	var requests requestCounter
	// asks holds the calls whose output is the person's answer.
	asks := map[string]bool{}
	err = transcript.ForEachLine(f, func(raw []byte) {
		raw = bytes.TrimSpace(raw)
		var line timelineLine
		// A torn or malformed line is skipped.
		if json.Unmarshal(raw, &line) != nil || !gate.admit(line.Ordinal) {
			return
		}
		var usage sessionLine
		// Only the fields requestCounter reads matter, and a line of another
		// shape has none of them.
		_ = json.Unmarshal(raw, &usage)
		if r, found := requests.count(usage); found {
			t.Requests = append(t.Requests, r)
		}

		p := line.Payload
		// thread_settings_applied is written while the thread is idle.
		if line.Type != "response_item" && line.Type != "event_msg" || p.Type == "thread_settings_applied" || line.Timestamp.IsZero() {
			return
		}
		var item timelineItem
		// Another kind of item may give a field another shape.
		_ = json.Unmarshal(p.Item, &item)
		afterWait := false
		switch p.Type {
		case "task_started":
			afterWait = true
		case "function_call", "custom_tool_call":
			if p.Name == "request_user_input" {
				asks[p.CallID] = true
			}
			t.ToolCalls = append(t.ToolCalls, ToolCall{ID: p.CallID, Name: p.Name, Arguments: p.Arguments, At: line.Timestamp})
		case "function_call_output":
			afterWait = asks[p.CallID]
		case "item_completed":
			switch item.Type {
			case "UserMessage":
				afterWait = true
			case "CommandExecution":
				if n := len(item.Command); n > 0 {
					t.Commands = append(t.Commands, Command{
						Script:  item.Command[n-1],
						Started: time.UnixMilli(p.StartedAtMS),
						Ended:   line.Timestamp,
						Failed:  item.ExitCode == nil || *item.ExitCode != 0,
					})
				}
			}
		}
		t.Lines = append(t.Lines, Activity{At: line.Timestamp, AfterWait: afterWait})
	})
	slices.SortStableFunc(t.Lines, func(x, y Activity) int { return x.At.Compare(y.At) })
	return t, err
}
