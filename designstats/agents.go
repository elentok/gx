package designstats

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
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
	id string
	// record is the id the Spend store holds the response under, "" when the
	// line lacks a part of it.
	record string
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
func (c *Cache) readAgents(mains []string) ([]agent, error) {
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
			a, err := c.agent(path)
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
