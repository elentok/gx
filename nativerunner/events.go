package nativerunner

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/nativerunner/turnerror"
)

// requiredCapabilities are the init capabilities the headless runner relies
// on: Prompt detects a started turn through command_lifecycle. Capabilities
// are checked rather than claude versions, since a version says nothing about
// which protocol features a build ships.
var requiredCapabilities = []string{"msg_lifecycle_v1"}

// event holds the few stream-json fields the headless runner reads. Claude
// adds event types and fields between releases, so anything unknown is
// ignored rather than rejected.
type event struct {
	Type      string `json:"type"`
	Subtype   string `json:"subtype"`
	UUID      string `json:"uuid"`
	SessionID string `json:"session_id"`
	// State is the session state on session_state_changed and the command
	// state on command_lifecycle.
	State           string `json:"state"`
	CommandUUID     string `json:"command_uuid"`
	Status          string `json:"status"`
	CompactMetadata struct {
		Trigger string `json:"trigger"`
	} `json:"compact_metadata"`
	// RequestID and Request describe a control_request claude sends; only
	// can_use_tool (a permission prompt) is read.
	RequestID string `json:"request_id"`
	Request   struct {
		Subtype     string          `json:"subtype"`
		ToolName    string          `json:"tool_name"`
		Input       json.RawMessage `json:"input"`
		Description string          `json:"description"`
	} `json:"request"`
	Capabilities  []string   `json:"capabilities"`
	Tasks         []struct{} `json:"tasks"`
	RateLimitInfo struct {
		Status   string `json:"status"`
		ResetsAt int64  `json:"resetsAt"`
	} `json:"rate_limit_info"`
	turnerror.Line
	// unknownCommand marks claude rejecting a "/" command. Claude words it in
	// different event shapes, so it is found in the raw line; assistant text is
	// skipped, since the agent may quote the phrase.
	unknownCommand bool
}

// parseEvent reports false for a line that isn't a JSON object with a type,
// e.g. a stray log line claude printed to stdout.
func parseEvent(line []byte) (event, bool) {
	var e event
	if json.Unmarshal(line, &e) != nil || e.Type == "" {
		return event{}, false
	}
	e.unknownCommand = e.Type != "assistant" && bytes.Contains(line, []byte("Unknown command:"))
	return e, true
}

// tracker is everything folded from claude's events. Status is derived from
// it, so a turn only counts as finished once nothing else will wake claude.
type tracker struct {
	sessionID string
	turn      int
	working   bool
	blocked   bool
	// permission is the open can_use_tool request. Claude writes it to
	// out.jsonl and nothing records our answer there, so replaying the file
	// after a restart rebuilds it until claude moves on.
	permission *permission
	// answered holds the request ids gx already answered. The replay rebuilds
	// permission from out.jsonl, so without this a restart would reopen them.
	// meta.json persists it.
	answered map[string]bool
	// turnCmd is set once a gx command has claimed the current turn, so a
	// second queued command starting inside it counts as a new turn.
	turnCmd bool
	// commands maps each gx command uuid to its last lifecycle state.
	commands map[string]string
	bgTasks  int
	resetAt  time.Time
	exited   bool
	// missingCap names the first required capability init did not list.
	missingCap string
	// finished is set by a result and cleared when a turn begins.
	finished bool
	// seen holds event uuids already applied, so replaying out.jsonl after a
	// reattach never counts an event twice.
	seen map[string]bool
	// unknownCommands counts "Unknown command:" rejections; a launch prompt
	// compares it against the count before it was sent.
	unknownCommands int
	errs            turnerror.Tracker
}

func (t *tracker) status() agentrunner.Status {
	st := agentrunner.Status{Turn: t.turn, SessionID: t.sessionID}
	switch {
	case t.exited:
		st.State = agentrunner.StateDone
	case t.blocked:
		st.State = agentrunner.StateBlocked
		st.BlockedReason = t.permission.reason()
		st.Pending = t.permission.pending()
	case t.busy():
		st.State = agentrunner.StateWorking
	default:
		st.State = agentrunner.StateIdle
		st.Background = t.bgTasks > 0
	}
	return st
}

// busy is a running turn or a queued gx command: what a new prompt would wait
// behind. Unlike Status it ignores background tasks, which don't hold claude.
func (t *tracker) busy() bool {
	return t.working || t.queued()
}

// permission is a tool-use request waiting for an allow or deny.
type permission struct {
	requestID string
	tool      string
	input     json.RawMessage
	desc      string
}

// pending is the Status view of p; nil for a block claude gave no detail on.
func (p *permission) pending() *agentrunner.Pending {
	if p == nil {
		return nil
	}
	return &agentrunner.Pending{
		ID: p.requestID, Tool: p.tool, Input: p.input, Description: p.desc,
		NotApprovable: slices.Contains(agentrunner.NotApprovableTools, p.tool),
	}
}

// reason names the tool and its input, so a person can judge the request
// without opening the log. A nil permission is a block claude gave no detail on.
func (p *permission) reason() string {
	if p == nil {
		return "waiting on a prompt"
	}
	return fmt.Sprintf("permission to use %s: %s", p.tool, p.input)
}

// queued reports a gx command claude accepted but has not started; claude
// will start it on its own once the current turn ends.
func (t *tracker) queued() bool {
	for _, state := range t.commands {
		if state == "queued" {
			return true
		}
	}
	return false
}

// apply folds one event into t.
func (t *tracker) apply(e event) {
	if e.UUID != "" {
		if t.seen[e.UUID] {
			return
		}
		if t.seen == nil {
			t.seen = map[string]bool{}
		}
		t.seen[e.UUID] = true
	}
	if e.unknownCommand {
		t.unknownCommands++
	}
	switch e.Type {
	case "system":
		switch e.Subtype {
		case "init":
			t.sessionID = e.SessionID
			t.missingCap = ""
			for _, c := range requiredCapabilities {
				if !slices.Contains(e.Capabilities, c) {
					t.missingCap = c
					break
				}
			}
		case "session_state_changed":
			switch e.State {
			case "running":
				t.blocked, t.permission = false, nil
				t.beginTurn()
			case "idle":
				t.blocked, t.permission = false, nil
				t.working = false
			case "requires_action":
				t.blocked = true
			}
		case "status":
			if e.Status == "compacting" {
				t.beginTurn()
			}
		case "compact_boundary":
			// An auto compaction happens inside a turn; only the one gx asked
			// for is a turn of its own.
			if e.CompactMetadata.Trigger == "manual" {
				t.working = false
			}
		case "background_tasks_changed":
			t.bgTasks = len(e.Tasks)
		}
	case "command_lifecycle":
		if t.commands == nil {
			t.commands = map[string]string{}
		}
		t.commands[e.CommandUUID] = e.State
		if e.State == "started" {
			if t.working && t.turnCmd {
				t.turn++
			}
			t.beginTurn()
			t.turnCmd = true
		}
	case "control_request":
		if e.Request.Subtype == "can_use_tool" && !t.answered[e.RequestID] {
			t.permission = &permission{requestID: e.RequestID, tool: e.Request.ToolName, input: e.Request.Input, desc: e.Request.Description}
			t.blocked = true
		}
	case "control_cancel_request":
		if t.permission != nil && t.permission.requestID == e.RequestID {
			t.permission, t.blocked = nil, false
		}
	case "rate_limit_event":
		t.resetAt = time.Time{}
		if e.RateLimitInfo.Status == "rejected" {
			t.resetAt = time.Unix(e.RateLimitInfo.ResetsAt, 0)
		}
	case "assistant", "stream_event":
		t.beginTurn()
		if e.Type == "assistant" {
			t.errs.Reply(e.UUID, e.Line)
		}
	case "result":
		t.working = false
		t.finished = true
		t.errs.Result(e.UUID, e.Line)
	}
}

// StatusTrail folds raw stream-json lines through the tracker and returns the
// Status after each one that parsed as an event, so `gx claude doctor` can
// assert on the same state machine the runner uses.
func StatusTrail(lines []json.RawMessage) []agentrunner.Status {
	t := tracker{answered: map[string]bool{}}
	var trail []agentrunner.Status
	for _, line := range lines {
		if e, ok := parseEvent(line); ok {
			t.apply(e)
			trail = append(trail, t.status())
		}
	}
	return trail
}

// ended reports a turn that ran to its result with no gx command left
// waiting for the next one.
func (t *tracker) ended() bool {
	return t.finished && !t.working && !t.queued()
}

func (t *tracker) beginTurn() {
	t.finished = false
	if !t.working {
		t.working = true
		t.turn++
		t.turnCmd = false
		t.errs.NewTurn()
	}
}

func (t *tracker) capabilityErr() error {
	if t.missingCap == "" {
		return nil
	}
	return fmt.Errorf("%w: %s", agentrunner.ErrMissingCapability, t.missingCap)
}

// started reports whether claude started the gx command uuid.
func (t *tracker) started(uuid string) bool {
	state := t.commands[uuid]
	return state == "started" || state == "completed"
}
