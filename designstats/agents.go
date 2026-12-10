package designstats

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/transcript"
)

type agentKind int

const (
	mainAgent agentKind = iota
	otherAgent
	claimAgent
	specAgent
	// firstReviewAgent starts the review step, laterReviewAgent only belongs to it.
	firstReviewAgent
	laterReviewAgent
	// writerAgent starts ticket writing, draftAgent only belongs to it.
	writerAgent
	draftAgent
)

var (
	writerDesc  = regexp.MustCompile(`(?i)^(writer \d|split .*ticket bodies)`)
	draftDesc   = regexp.MustCompile(`(?i)^(Draft (impl )?ticket|Draft tickets|Draft .*breakdown)`)
	amendDesc   = regexp.MustCompile(`(?i)^(Amend|Apply|Fix) `)
	reviewDesc  = regexp.MustCompile(`(?i)review`)
	againDesc   = regexp.MustCompile(`(?i)second|re-review`)
	specDesc    = regexp.MustCompile(`(?i)^(Draft|Write) .*spec|^Draft the design spec`)
	claimChecks = []string{"claim check pass 1", "claim check pass 2"}
)

func subagentKind(desc string) agentKind {
	switch {
	case slices.Contains(claimChecks, desc):
		return claimAgent
	case writerDesc.MatchString(desc):
		return writerAgent
	case draftDesc.MatchString(desc):
		return draftAgent
	case amendDesc.MatchString(desc):
		return laterReviewAgent
	case reviewDesc.MatchString(desc):
		if againDesc.MatchString(desc) {
			return laterReviewAgent
		}
		return firstReviewAgent
	case specDesc.MatchString(desc):
		return specAgent
	}
	return otherAgent
}

type activity struct {
	at time.Time
	// afterWait marks a line whose gap from the one before it was spent waiting
	// for the person.
	afterWait bool
}

type toolCall struct {
	at    time.Time
	name  string
	input struct {
		Command  string `json:"command"`
		FilePath string `json:"file_path"`
		Skill    string `json:"skill"`
		To       string `json:"to"`
	}
	id string
}

type toolResult struct {
	at     time.Time
	failed bool
}

// response is one API response.
type response struct {
	at time.Time
	// id marks a response that another transcript can repeat, "" for one that
	// cannot be repeated.
	id     string
	cost   float64
	model  string
	tokens int
	// context is the request's input, cache read and cache write.
	context int
}

// sentMessage is a message that continues a subagent.
type sentMessage struct {
	at     time.Time
	id, to string
}

// agent is one transcript: a main session or a subagent.
type agent struct {
	kind agentKind
	// id and label name a subagent: what a message to it targets, and the
	// description or task_name it was spawned with.
	id, label string
	// toolIDs holds the id of every tool call.
	toolIDs   []string
	sent      []sentMessage
	lines     []activity // in time order, never empty
	responses []response
	calls     []toolCall
	results   map[string]toolResult
}

func (a agent) start() time.Time { return a.lines[0].at }

func (a agent) end() time.Time { return a.lines[len(a.lines)-1].at }

// busy is the intervals in which the agent worked.
func (a agent) busy() []span {
	var out []span
	for i := 1; i < len(a.lines); i++ {
		if !a.lines[i].afterWait {
			out = append(out, span{a.lines[i-1].at, a.lines[i].at})
		}
	}
	return out
}

// step is the step a subagent's messages belong to, noStep for a main session.
func (a agent) step(windows []window) stepName {
	switch a.kind {
	case specAgent:
		return specStep
	case firstReviewAgent, laterReviewAgent:
		return reviewStep
	case writerAgent, draftAgent:
		return writingStep
	case otherAgent:
		if at := stepAt(windows, a.start()); at != noStep {
			return at
		}
		return writingStep
	}
	return noStep
}

// readAgents reads each main transcript and its subagents', leaving out the
// ones that are missing or have no dated lines.
func readAgents(mains []string) ([]agent, error) {
	var agents []agent
	for _, main := range slices.Sorted(slices.Values(mains)) {
		subs, err := filepath.Glob(filepath.Join(strings.TrimSuffix(main, ".jsonl"), "subagents", "*.jsonl"))
		if err != nil {
			return nil, err
		}
		for _, path := range append([]string{main}, subs...) {
			kind, id, label := mainAgent, "", ""
			if path != main {
				desc, err := description(strings.TrimSuffix(path, ".jsonl") + ".meta.json")
				if err != nil {
					return nil, err
				}
				kind, label = subagentKind(desc), desc
				id = strings.TrimPrefix(strings.TrimSuffix(filepath.Base(path), ".jsonl"), "agent-")
			}
			a, err := readAgent(path)
			if err != nil {
				return nil, err
			}
			if len(a.lines) == 0 {
				continue
			}
			a.kind, a.id, a.label = kind, id, label
			agents = append(agents, a)
		}
	}
	return agents, nil
}

func description(metaPath string) (string, error) {
	raw, err := os.ReadFile(metaPath)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var meta struct {
		Description string `json:"description"`
	}
	err = json.Unmarshal(raw, &meta)
	return meta.Description, err
}

func readAgent(path string) (agent, error) {
	a := agent{results: map[string]toolResult{}}
	all, ok, err := transcript.ReadAll(path)
	if err != nil || !ok {
		return a, err
	}
	for _, l := range all {
		if l.Type == "assistant" {
			a.responses = append(a.responses, response{
				at:      l.Timestamp,
				id:      l.MessageID(),
				cost:    metrics.TurnCost(l.Usage),
				model:   l.Usage.Model,
				tokens:  l.Usage.Occupancy() + l.Usage.OutputTokens,
				context: l.Usage.Occupancy(),
			})
		}
	}

	// ReadAll drops the content blocks, and all but one line of a response.
	f, err := os.Open(path)
	if err != nil {
		return a, err
	}
	defer f.Close()
	// asks holds the calls whose result is the person's answer.
	asks := map[string]bool{}
	err = transcript.ForEachLine(f, func(raw []byte) {
		var entry struct {
			Type      string `json:"type"`
			Timestamp string `json:"timestamp"`
			Message   struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(bytes.TrimSpace(raw), &entry) != nil || entry.Type != "user" && entry.Type != "assistant" {
			return
		}
		at, err := time.Parse(time.RFC3339Nano, entry.Timestamp)
		if err != nil {
			return
		}
		var blocks []struct {
			Type      string          `json:"type"`
			ID        string          `json:"id"`
			Name      string          `json:"name"`
			Input     json.RawMessage `json:"input"`
			ToolUseID string          `json:"tool_use_id"`
			IsError   bool            `json:"is_error"`
		}
		// A typed prompt's content is a string, which holds no blocks.
		_ = json.Unmarshal(entry.Message.Content, &blocks)
		results, answered := 0, false
		for _, b := range blocks {
			switch b.Type {
			case "tool_use":
				call := toolCall{at: at, name: b.Name, id: b.ID}
				// An input of another shape has none of the fields read here.
				_ = json.Unmarshal(b.Input, &call.input)
				a.calls = append(a.calls, call)
				a.toolIDs = append(a.toolIDs, b.ID)
				if b.Name == "SendMessage" {
					a.sent = append(a.sent, sentMessage{at: at, id: b.ID, to: call.input.To})
				}
				if b.Name == "AskUserQuestion" || b.Name == "ExitPlanMode" {
					asks[b.ID] = true
				}
			case "tool_result":
				results++
				answered = answered || asks[b.ToolUseID]
				a.results[b.ToolUseID] = toolResult{at: at, failed: b.IsError}
			}
		}
		a.lines = append(a.lines, activity{at: at, afterWait: entry.Type == "user" && (results == 0 || answered)})
	})
	slices.SortStableFunc(a.lines, func(x, y activity) int { return x.at.Compare(y.at) })
	return a, err
}
