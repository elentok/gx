package designstats

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"time"

	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/transcript"
)

// block is a content block of a user or assistant line.
type block struct {
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
}

func (b block) call(at time.Time) toolCall {
	call := toolCall{at: at, name: b.Name, id: b.ID}
	// An input of another shape has none of the fields read here.
	_ = json.Unmarshal(b.Input, &call.input)
	return call
}

// parseBlocks reads a dated user or assistant line, ok false for any other.
func parseBlocks(raw []byte) (kind string, at time.Time, blocks []block, ok bool) {
	var entry struct {
		Type      string `json:"type"`
		Timestamp string `json:"timestamp"`
		Message   struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(bytes.TrimSpace(raw), &entry) != nil || entry.Type != "user" && entry.Type != "assistant" {
		return "", at, nil, false
	}
	at, err := time.Parse(time.RFC3339Nano, entry.Timestamp)
	if err != nil {
		return "", at, nil, false
	}
	// A typed prompt's content is a string, which holds no blocks.
	_ = json.Unmarshal(entry.Message.Content, &blocks)
	return entry.Type, at, blocks, true
}

// agentState is what the lines of one transcript show of its agent.
type agentState struct {
	// messages keeps one line per response, without its content blocks.
	messages transcript.MessageLines
	toolIDs  []string
	sent     []sentMessage
	lines    []activity // in file order
	calls    []toolCall
	results  map[string]toolResult
	// asks holds the calls whose result is the person's answer.
	asks map[string]bool
}

func newAgentState() *agentState {
	return &agentState{results: map[string]toolResult{}, asks: map[string]bool{}}
}

func (s *agentState) add(raw []byte) {
	s.messages.Add(raw)
	kind, at, blocks, ok := parseBlocks(raw)
	if !ok {
		return
	}
	results, answered := 0, false
	for _, b := range blocks {
		switch b.Type {
		case "tool_use":
			call := b.call(at)
			s.calls = append(s.calls, call)
			s.toolIDs = append(s.toolIDs, b.ID)
			if b.Name == "SendMessage" {
				s.sent = append(s.sent, sentMessage{at: at, id: b.ID, to: call.input.To})
			}
			if b.Name == "AskUserQuestion" || b.Name == "ExitPlanMode" {
				s.asks[b.ID] = true
			}
		case "tool_result":
			results++
			answered = answered || s.asks[b.ToolUseID]
			s.results[b.ToolUseID] = toolResult{at: at, failed: b.IsError}
		}
	}
	s.lines = append(s.lines, activity{at: at, afterWait: kind == "user" && (results == 0 || answered)})
}

func (s *agentState) clone() *agentState {
	return &agentState{
		messages: s.messages.Clone(),
		toolIDs:  slices.Clone(s.toolIDs),
		sent:     slices.Clone(s.sent),
		lines:    slices.Clone(s.lines),
		calls:    slices.Clone(s.calls),
		results:  maps.Clone(s.results),
		asks:     maps.Clone(s.asks),
	}
}

// agent is the state's agent, which later lines do not change.
func (s *agentState) agent() agent {
	own := s.clone()
	a := agent{toolIDs: own.toolIDs, sent: own.sent, lines: own.lines, calls: own.calls, results: own.results}
	slices.SortStableFunc(a.lines, func(x, y activity) int { return x.at.Compare(y.at) })
	for l := range own.messages.All() {
		if l.Type != "assistant" {
			continue
		}
		r := response{
			at:      l.Timestamp,
			id:      l.MessageID(),
			cost:    metrics.TurnCost(l.Usage),
			model:   l.Usage.Model,
			tokens:  l.Usage.Occupancy() + l.Usage.OutputTokens,
			context: l.Usage.Occupancy(),
		}
		if l.RequestID() != "" && l.MessageID() != "" && r.tokens > 0 {
			r.record = l.RequestID() + "/" + l.MessageID()
		}
		a.responses = append(a.responses, r)
	}
	return a
}

// mainState is what telling the Design of a main transcript needs.
type mainState struct {
	// cwd is the directory the session started in, from the first line naming one.
	cwd     string
	cwdSeen bool
	// mentionsStep says whether the transcript can have set a design step; calls
	// are those of the lines that mention one.
	mentionsStep bool
	calls        []toolCall
}

func (s *mainState) add(raw []byte) {
	if !s.cwdSeen {
		if m := cwdField.FindSubmatch(raw); m != nil {
			s.cwdSeen = true
			// A value that does not decode leaves the cwd unknown.
			_ = json.Unmarshal(m[1], &s.cwd)
		}
	}
	if !mentionsStep(raw) {
		return
	}
	s.mentionsStep = true
	_, at, blocks, _ := parseBlocks(raw)
	for _, b := range blocks {
		if b.Type == "tool_use" {
			s.calls = append(s.calls, b.call(at))
		}
	}
}

func (s *mainState) clone() *mainState {
	out := *s
	out.calls = slices.Clone(s.calls)
	return &out
}
