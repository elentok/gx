package transcript

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	exitCodeText     = regexp.MustCompile(`Exit code (\d+)`)
	summaryExitCode  = regexp.MustCompile(`exit code (\d+)`)
	outputPathText   = regexp.MustCompile(`Output is being written to: (\S+\.output)`)
	notificationKill = map[string]string{
		"completed": TaskOutcomeSuccess,
		"failed":    TaskOutcomeFailure,
		"killed":    TaskOutcomeKilled,
		"stopped":   TaskOutcomeKilled,
	}
)

// taskRecordLine is the part of a transcript line ReadTaskRecords reads.
type taskRecordLine struct {
	Type        string          `json:"type"`
	Subtype     string          `json:"subtype"`
	Operation   string          `json:"operation"`
	IsSidechain bool            `json:"isSidechain"`
	Timestamp   string          `json:"timestamp"`
	Content     string          `json:"content"` // a queue-operation's notification text
	Message     json.RawMessage `json:"message"`
	// Raw because a failed call writes a string here, not an object.
	ToolUseResult json.RawMessage `json:"toolUseResult"`
}

type taskRecordResult struct {
	BackgroundTaskID string `json:"backgroundTaskId"`
	StoppedTaskID    string `json:"task_id"`
	MonitorTaskID    string `json:"taskId"`
	TimeoutMs        *int64 `json:"timeoutMs"`
	AgentID          string `json:"agentId"`
	Status           string `json:"status"`
	ResolvedModel    string `json:"resolvedModel"`
	// ResumedAgentID is set on the SendMessage result that wakes a finished agent.
	ResumedAgentID string `json:"resumedAgentId"`
	OutputFile     string `json:"outputFile"`
	Description    string `json:"description"`
	// A TaskOutput result: {retrieval_status, task: {task_id, ...}}.
	RetrievalStatus string `json:"retrieval_status"`
	Task            struct {
		TaskID string `json:"task_id"`
	} `json:"task"`
}

// ReadTaskRecords parses the parent transcript at path into task records:
// background shells, subagents and foreground calls. Sidechain lines are
// skipped. The records hold parse results only; the clock-based rules run at
// assembly. The same scan also returns the current turn's open calls, exactly
// as ReadInFlightTools lists them.
func ReadTaskRecords(path string) ([]TaskRecord, []InFlightTool, error) {
	scan, err := scanTaskRecords(path, false)
	if err != nil {
		return nil, nil, err
	}
	return scan.records, scan.inFlight, nil
}

// ReadSubagentTaskRecords is ReadTaskRecords for a Claude subagent file, whose
// lines are all sidechain lines and so all count.
func ReadSubagentTaskRecords(path string) ([]TaskRecord, []InFlightTool, error) {
	scan, err := scanTaskRecords(path, true)
	if err != nil {
		return nil, nil, err
	}
	return scan.records, scan.inFlight, nil
}

// taskScan is one pass over a transcript: the task records, the open calls,
// and the line counts the background-task view needs to tell a missing or
// unreadable file from an empty one.
type taskScan struct {
	records  []TaskRecord
	inFlight []InFlightTool
	missing  bool
	nonBlank int
	parsed   int
}

func scanTaskRecords(path string, keepSidechain bool) (taskScan, error) {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return taskScan{missing: true}, nil
		}
		return taskScan{}, err
	}
	defer f.Close()

	s := newTaskScanner(keepSidechain)
	if err := ForEachLine(f, s.add); err != nil {
		return taskScan{}, err
	}
	return s.scan(), nil
}

// taskScanner builds a taskScan one line at a time.
type taskScanner struct {
	keepSidechain bool

	recs             []*TaskRecord
	open             inFlightTracker
	byUse, byTask    map[string]*TaskRecord
	nonBlank, parsed int
}

func newTaskScanner(keepSidechain bool) *taskScanner {
	return &taskScanner{keepSidechain: keepSidechain, byUse: map[string]*TaskRecord{}, byTask: map[string]*TaskRecord{}}
}

// scan is a copy that later lines do not change. A record's pointer fields are
// shared: the scanner replaces them and never writes through them.
func (s *taskScanner) scan() taskScan {
	records := make([]TaskRecord, len(s.recs))
	for i, r := range s.recs {
		records[i] = *r
	}
	return taskScan{records: records, inFlight: s.open.result(), nonBlank: s.nonBlank, parsed: s.parsed}
}

func (s *taskScanner) add(b []byte) {
	if len(bytes.TrimSpace(b)) == 0 {
		return
	}
	s.nonBlank++
	var l taskRecordLine
	if json.Unmarshal(b, &l) != nil {
		return
	}
	s.parsed++
	if l.IsSidechain && !s.keepSidechain {
		return
	}
	if l.Type == "assistant" || l.Type == "user" {
		var m struct {
			Content json.RawMessage `json:"content"`
		}
		_ = json.Unmarshal(l.Message, &m)
		s.open.feed(l.Type, m.Content)
	}
	ts, tsErr := time.Parse(time.RFC3339Nano, l.Timestamp)
	if tsErr != nil {
		return
	}
	var res taskRecordResult
	_ = json.Unmarshal(l.ToolUseResult, &res)
	applyReports(s.recs, l, res, string(b), ts)
	switch l.Type {
	case "assistant":
		s.addLaunches(l, ts)
	case "system":
		if l.Subtype != "turn_duration" {
			return
		}
		for _, r := range s.recs {
			// A subagent with an id is async or already answered.
			foreground := r.Kind == TaskKindCall || (r.Kind == TaskKindSubagent && r.ID == "")
			if foreground && r.End == nil && r.TurnEnd.IsZero() {
				r.TurnEnd = ts
			}
		}
	case "queue-operation":
		if l.Operation == "enqueue" {
			applyNotification(l.Content, ts, s.byTask)
		}
	case "user":
		var text string
		var m struct {
			Content json.RawMessage `json:"content"`
		}
		if json.Unmarshal(l.Message, &m) == nil && json.Unmarshal(m.Content, &text) == nil {
			applyNotification(text, ts, s.byTask)
			return
		}
		s.addResults(l, res, ts)
	}
	// A launch result with no tool_use of its own in the transcript, on a
	// line of any type, still starts a background task.
	if id, kind := res.launch(); id != "" && s.byTask[id] == nil {
		r := &TaskRecord{Kind: kind, TaskID: id, Label: res.Description, StartedAt: ts}
		if kind == TaskKindSubagent {
			r.ID = id
		}
		if kind == TaskKindMonitor {
			r.Timeout = time.Duration(*res.TimeoutMs) * time.Millisecond
		}
		s.byTask[id] = r
		s.recs = append(s.recs, r)
	}
}

// addLaunches records the calls an assistant line starts.
func (s *taskScanner) addLaunches(l taskRecordLine, ts time.Time) {
	for id, u := range taskToolUses(l.Message) {
		r := &TaskRecord{Kind: TaskKindCall, Label: u.label(), StartedAt: ts, Command: u.Command}
		switch u.name {
		case "Monitor":
			r.Kind = TaskKindMonitor
		case "Agent", "Task":
			r.Kind = TaskKindSubagent
			r.CallID = id
			r.Prompt, r.SubagentType = u.Prompt, u.SubagentType
		default:
			if u.RunInBackground {
				r.Kind = TaskKindShell
			}
		}
		s.byUse[id] = r
		s.recs = append(s.recs, r)
	}
}

// addResults applies the tool results of a user line.
func (s *taskScanner) addResults(l taskRecordLine, res taskRecordResult, ts time.Time) {
	if r := s.byTask[res.StoppedTaskID]; r != nil && res.StoppedTaskID != "" && r.End == nil {
		r.End = &TaskEnd{At: ts, Outcome: TaskOutcomeKilled, Source: TaskEndTaskStop}
	}
	resumeAgent(s.recs, res.ResumedAgentID, ts, s.byTask)
	for _, item := range toolResults(l.Message) {
		r := s.byUse[item.id]
		if r == nil {
			continue
		}
		switch {
		case r.Kind == TaskKindMonitor:
			if res.TimeoutMs != nil && res.MonitorTaskID != "" {
				r.Timeout = time.Duration(*res.TimeoutMs) * time.Millisecond
				r.TaskID = res.MonitorTaskID
				s.byTask[res.MonitorTaskID] = r
			}
		case r.Kind == TaskKindSubagent && res.Status == "async_launched":
			r.ID, r.TaskID, r.Model = res.AgentID, res.AgentID, res.ResolvedModel
			r.OutputPath = usableOutputPath(res.OutputFile)
			if res.AgentID != "" {
				s.byTask[res.AgentID] = r
			}
		case res.BackgroundTaskID != "":
			r.Kind, r.TaskID = TaskKindShell, res.BackgroundTaskID
			s.byTask[res.BackgroundTaskID] = r
			if p := outputPathText.FindStringSubmatch(item.text); p != nil {
				r.OutputPath = p[1]
			}
		case (r.Kind == TaskKindCall || r.Kind == TaskKindSubagent) && r.End == nil:
			if res.AgentID != "" {
				r.ID = res.AgentID
			}
			end := &TaskEnd{At: ts, Outcome: TaskOutcomeSuccess, Source: TaskEndToolResult}
			if item.isError {
				end.Outcome = TaskOutcomeFailure
				if m := exitCodeText.FindStringSubmatch(item.text); m != nil {
					r.ExitCode = atoiPtr(m[1])
				}
			}
			r.End = end
		}
	}
}

// resumeAgent runs the subagent's record again from at, as a background task:
// the same agent id notifies again when it finishes. The record keeps its call
// id, so the call still opens the subagent's page.
func resumeAgent(recs []*TaskRecord, agentID string, at time.Time, byTask map[string]*TaskRecord) {
	if agentID == "" {
		return
	}
	for _, r := range recs {
		if r.Kind != TaskKindSubagent || r.ID != agentID {
			continue
		}
		r.TaskID, r.StartedAt = agentID, at
		r.End, r.TurnEnd = nil, time.Time{}
		r.Reported, r.ReportedAt, r.AwaitingTurnEnd = false, time.Time{}, false
		// The last notice's totals are stale; the subagent file has live ones.
		r.UsageFinal = false
		byTask[agentID] = r
		return
	}
}

// applyNotification records final outcomes and activity on the named task.
func applyNotification(text string, at time.Time, byTask map[string]*TaskRecord) {
	notice, isNotice := classifyNotification(text)
	if !isNotice {
		return
	}
	r := byTask[tagValue(text, "task-id")]
	if r == nil {
		return
	}
	if notice.Interim {
		if r.Kind == TaskKindSubagent && r.End == nil && !r.Reported && at.After(r.interimAt) {
			r.interimAt = at
		}
		return
	}
	outcome := notice.Outcome
	if outcome == "" {
		// A Monitor event notice. The expiry notice lands after the timeout, so
		// the time test leaves it out, not its text.
		if r.Kind == TaskKindMonitor && r.Timeout > 0 && at.Before(r.StartedAt.Add(r.Timeout)) {
			r.EventCount++
			r.LastEventAt = at
		}
		return
	}
	if p := usableOutputPath(tagValue(text, "output-file")); p != "" {
		r.OutputPath = p
	}
	if r.Kind == TaskKindSubagent {
		tokens, tokErr := strconv.Atoi(tagValue(text, "subagent_tokens"))
		calls, callErr := strconv.Atoi(tagValue(text, "tool_uses"))
		if tokErr == nil && callErr == nil {
			r.Tokens, r.ToolCalls, r.UsageFinal = tokens, calls, true
		}
	}
	if r.End != nil && r.End.Source == TaskEndNotification {
		return
	}
	r.End = &TaskEnd{At: at, Outcome: outcome, Source: TaskEndNotification}
	if m := summaryExitCode.FindStringSubmatch(tagValue(text, "summary")); m != nil {
		r.ExitCode = atoiPtr(m[1])
	}
}

func atoiPtr(s string) *int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return nil
	}
	return &n
}

// tagValue is the trimmed text of the first <tag>...</tag> in s.
func tagValue(s, tag string) string {
	_, rest, ok := strings.Cut(s, "<"+tag+">")
	if !ok {
		return ""
	}
	v, _, _ := strings.Cut(rest, "</"+tag+">")
	return strings.TrimSpace(v)
}

// usableOutputPath drops the directory-only path some results carry.
func usableOutputPath(p string) string {
	if strings.HasSuffix(p, "/") {
		return ""
	}
	return p
}

type taskUse struct {
	toolUseInput
	Prompt          string `json:"prompt"`
	SubagentType    string `json:"subagent_type"`
	name            string
	RunInBackground boolOrString `json:"run_in_background"`
}

// boolOrString is a flag Claude Code often writes as "true" or "false".
type boolOrString bool

func (b *boolOrString) UnmarshalJSON(raw []byte) error {
	switch string(raw) {
	case `true`, `"true"`:
		*b = true
	case `false`, `"false"`, `null`:
		*b = false
	default:
		return fmt.Errorf("not a boolean: %s", raw)
	}
	return nil
}

// taskToolUses reads the Bash, Monitor and Agent (or legacy Task) launches of
// an assistant message by tool_use id.
func taskToolUses(message json.RawMessage) map[string]taskUse {
	var m struct {
		Content []json.RawMessage `json:"content"`
	}
	if json.Unmarshal(message, &m) != nil {
		return nil
	}
	out := map[string]taskUse{}
	for _, raw := range m.Content {
		// Block by block, so one input that does not decode drops only itself.
		var c struct {
			Type  string  `json:"type"`
			ID    string  `json:"id"`
			Name  string  `json:"name"`
			Input taskUse `json:"input"`
		}
		if json.Unmarshal(raw, &c) != nil {
			continue
		}
		switch c.Name {
		case "Bash", "Monitor", "Agent", "Task":
			if c.Type == "tool_use" {
				c.Input.name = c.Name
				out[c.ID] = c.Input
			}
		}
	}
	return out
}

type toolResultItem struct {
	id      string
	text    string
	isError bool
}

func toolResults(message json.RawMessage) []toolResultItem {
	var m struct {
		Content []struct {
			Type      string          `json:"type"`
			ToolUseID string          `json:"tool_use_id"`
			IsError   bool            `json:"is_error"`
			Content   json.RawMessage `json:"content"`
		} `json:"content"`
	}
	if json.Unmarshal(message, &m) != nil {
		return nil
	}
	var out []toolResultItem
	for _, c := range m.Content {
		if c.Type != "tool_result" {
			continue
		}
		var text string
		if json.Unmarshal(c.Content, &text) != nil {
			var parts []struct {
				Text string `json:"text"`
			}
			_ = json.Unmarshal(c.Content, &parts)
			for _, p := range parts {
				text += p.Text + "\n"
			}
		}
		out = append(out, toolResultItem{id: c.ToolUseID, text: text, isError: c.IsError})
	}
	return out
}
