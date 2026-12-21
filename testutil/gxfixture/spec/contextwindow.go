package spec

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/elentok/gx/testutil/gxfixture/bgtx"
	"github.com/elentok/gx/tickets"
)

// Models of the cost-popover sessions. costFallbackModel has no Claude price row
// for its version. costCodexModel is the model the Codex fake writes itself, so
// its own request and the seeded ones are priced together.
const (
	costMainModel     = "claude-opus-5-5"
	costSubModel      = "claude-sonnet-5-5"
	costFallbackModel = "claude-haiku-4-6"
	costCodexModel    = "gpt-6.1-sol"
)

// CostPopoverKey is the key of the one-model Claude session: a flow appends a
// usage line to its transcript.
const CostPopoverKey = "claude-one-model"

// CostPopoverScenario seeds the sessions the cost popover is read on: (a) one
// Claude model, no subagents; (b) three Claude models over a main transcript and
// two subagent files, with one-hour writes and one fallback-priced model; (c) a
// Codex rollout with reasoning tokens; (d) a harness that is neither; (e) a
// Codex thread with no token-count event. Only (a) is keyed.
func CostPopoverScenario() scenario {
	sc := scenario{
		Codex:        true,
		Chat:         true,
		DesignSteps:  map[string]string{},
		ProjectExtra: map[string]string{},
		Sessions:     costSessions(),
	}
	addNoChatAgents(&sc)
	return sc
}

// costSessions returns the four cost sessions both the cost popover and the
// context-window scenarios seed. It returns a new slice on every call.
func costSessions() []sessionSpec {
	return []sessionSpec{
		{Project: project, Prompt: "hello", Read: true, Key: CostPopoverKey, BgSeed: oneModelSeed},
		{Project: project, Prompt: "hello", Read: true, BgSeed: threeModelSeed},
		{Project: project, Harness: "codex", Prompt: "hello", Read: true, BgSeed: codexSeed},
		// No prompt: the fake writes a token-count event after every turn.
		{Project: project, Harness: "codex"},
	}
}

func oneModelSeed(now time.Time, _ bgtx.Paths) bgtx.Seed {
	reply := bgtx.ClaudeReply{Model: costMainModel, Input: 1_200, Output: 3_400, CacheRead: 42_000, Write5: 9_000}
	return bgtx.Seed{Lines: []string{reply.Line("one", now.Add(-time.Minute))}}
}

func threeModelSeed(now time.Time, p bgtx.Paths) bgtx.Seed {
	at := now.Add(-time.Minute)
	main := bgtx.ClaudeReply{Model: costMainModel, Input: 2_000, Output: 6_000, CacheRead: 80_000, Write5: 12_000, Write1: 20_000}
	subs := []bgtx.ClaudeReply{
		{Model: costSubModel, Input: 1_500, Output: 4_000, CacheRead: 30_000, Write1: 8_000},
		{Model: costFallbackModel, Input: 900, Output: 1_000, CacheRead: 10_000, Write5: 3_000},
	}
	seed := bgtx.Seed{Lines: []string{main.Line("three-main", at)}}
	for i, r := range subs {
		id := fmt.Sprintf("a0c057%02d", i)
		seed.Files = append(seed.Files, bgtx.File{
			Path:    filepath.Join(p.Subagents, "agent-"+id+".jsonl"),
			Content: r.Line("three-"+id, at) + "\n",
		})
	}
	return seed
}

func codexSeed(now time.Time, _ bgtx.Paths) bgtx.Seed {
	return bgtx.Seed{Lines: bgtx.CodexLines(costCodexModel, now.Add(-time.Minute), []bgtx.CodexRequest{
		{Input: 20_000, Cached: 8_000, Output: 1_500, Reasoning: 900},
		{Input: 24_000, Cached: 18_000, Output: 2_500, Reasoning: 1_600},
	})}
}

// noChatProject runs the fixture-only NoChat harness by default, so its Design
// sessions have no chat reader.
const noChatProject = "nochat"

// addNoChatAgents adds a plain Agents session on the NoChat harness, and a project
// that defaults to it with its own Design session.
func addNoChatAgents(sc *scenario) {
	const mapAddr = "design-nochat"
	sc.Sessions = append(sc.Sessions, sessionSpec{Project: project, Harness: "nochat"})
	sc.Epics = append(sc.Epics, epic{noChatProject, mapAddr, nil})
	sc.DesignSteps[noChatProject+":"+mapAddr] = string(tickets.StepResolveTickets)
	sc.OwnRepos = append(sc.OwnRepos, noChatProject)
	sc.ProjectExtra[noChatProject] = `,"agents":{"default-harness":"nochat"}`
	sc.OpenDesigns = append(sc.OpenDesigns, noChatProject+":"+mapAddr)
}

// ContextWindowScenario lists the sessions the context-window flows read. The
// keyed ones (Output.Transcripts) take another usage line from a flow.
func ContextWindowScenario() scenario {
	const mapAddr = "design-epic"
	// finish ends the session, which hides its composer.
	finish := func(s sessionSpec) sessionSpec {
		s.Finish = true
		return s
	}
	sc := scenario{
		Codex:       true,
		Chat:        true,
		Epics:       []epic{{project, mapAddr, nil}},
		DesignSteps: map[string]string{project + ":" + mapAddr: "resolve-tickets"},
		Sessions: []sessionSpec{
			{Project: project, Prompt: "hello", Read: true, Tokens: 40_000, Key: "green"},
			{Project: project, Prompt: "hello", Read: true, Tokens: 90_000, Key: "yellow"},
			{Project: project, Prompt: "hello", Read: true, Tokens: 128_000, Key: "orange"},
			{Project: project, Prompt: "hello", Read: true, Tokens: 170_000, Key: "red"},
			{Project: project},
			finish(sessionSpec{Project: project, Prompt: "hello", Read: true, Tokens: 40_000}),
			{Project: project, Prompt: "hello", Read: true, Tokens: 128_000, Link: project + ":" + mapAddr},
			{Project: project, Prompt: "hello", Read: true, Tokens: 90_000, Steps: []commandStep{{Prompt: "/compact", Turn: true}}, Key: "compact"},
			{Project: project, Prompt: "hello", Read: true, NoTranscript: true},
			{Project: project, Harness: "codex", Prompt: "hello", Read: true, Tokens: 90_000},
		},
	}
	// The cost popover steps of the same flow read these sessions.
	sc.Sessions = append(sc.Sessions, costSessions()...)
	addQueueAgent(&sc)
	addDesignAgents(&sc)
	addNoChatAgents(&sc)
	return sc
}
