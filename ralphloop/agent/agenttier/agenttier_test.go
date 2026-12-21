package agenttier

import (
	"slices"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/agent/agentargs"
)

// notARepo is a cwd git cannot read, so AgentArgs adds no git roots.
const notARepo = "/nonexistent/not-a-repo"

func TestResolveTier(t *testing.T) {
	agents := config.DefaultAgentsConfig()
	agents.Codex.Light.Effort = ""

	for _, tc := range []struct {
		name         string
		agent        agent.AgentKind
		tier         agent.Tier
		wantModel    string
		wantEffort   string
		wantFlagTail []string
	}{
		{"claude light has no effort", agent.AgentClaude, agent.TierLight, "haiku", "", []string{"--model", "haiku"}},
		{"claude worker", agent.AgentClaude, agent.TierWorker, "sonnet", "medium", []string{"--model", "sonnet", "--effort", "medium"}},
		{"claude strongest", agent.AgentClaude, agent.TierStrongest, "opus", "high", []string{"--model", "opus", "--effort", "high"}},
		{"codex light with empty effort", agent.AgentCodex, agent.TierLight, "gpt-6-luna", "", []string{"--model", "gpt-6-luna"}},
		{"codex worker", agent.AgentCodex, agent.TierWorker, "gpt-6.1-sol", "medium", []string{"--model", "gpt-6.1-sol", "-c", `model_reasoning_effort="medium"`}},
		{"codex strongest", agent.AgentCodex, agent.TierStrongest, "gpt-6-astra", "high", []string{"--model", "gpt-6-astra", "-c", `model_reasoning_effort="high"`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model, effort := ResolveTier(agents, tc.agent, tc.tier)
			if model != tc.wantModel || effort != tc.wantEffort {
				t.Fatalf("ResolveTier = %q, %q; want %q, %q", model, effort, tc.wantModel, tc.wantEffort)
			}
			args := agentargs.AgentArgs(agentargs.LaunchOptions{Kind: tc.agent, Cwd: notARepo, ScratchDir: "scratch", EpicName: "epic", Model: model, Effort: effort})
			if !slices.Equal(args[len(args)-len(tc.wantFlagTail):], tc.wantFlagTail) {
				t.Errorf("args = %v, want tail %v", args, tc.wantFlagTail)
			}
		})
	}

	t.Run("empty model and effort give no flags", func(t *testing.T) {
		empty := config.AgentsConfig{}
		model, effort := ResolveTier(empty, agent.AgentClaude, agent.TierStrongest)
		if model != "" || effort != "" {
			t.Fatalf("ResolveTier = %q, %q; want empty", model, effort)
		}
		args := agentargs.AgentArgs(agentargs.LaunchOptions{Kind: agent.AgentClaude, Cwd: notARepo, ScratchDir: "scratch", EpicName: "epic", Model: model, Effort: effort})
		if slices.Contains(args, "--model") || slices.Contains(args, "--effort") {
			t.Errorf("args = %v, want no model or effort flag", args)
		}
	})
}

func TestResolveJudge(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, global, project string
		agent                 agent.AgentKind
		wantModel, wantEffort string
	}{
		{"claude default is the worker model", `{}`, `{}`, agent.AgentClaude, "sonnet", "medium"},
		{"codex default is the worker model", `{}`, `{}`, agent.AgentCodex, "gpt-6.1-sol", "medium"},
		{"follows a global worker model, not its effort",
			`{"agents": {"claude": {"model": "g", "effort": "high"}}}`, `{}`, agent.AgentClaude, "g", "medium"},
		{"follows a project worker model",
			`{"agents": {"claude": {"model": "g"}}}`, `{"agents": {"claude": {"model": "p"}}}`, agent.AgentClaude, "p", "medium"},
		{"a global judge model wins over a project worker model",
			`{"agents": {"codex": {"judge": {"model": " j "}}}}`, `{"agents": {"codex": {"model": "p"}}}`, agent.AgentCodex, "j", "medium"},
		{"a project judge pair wins",
			`{"agents": {"claude": {"judge": {"model": "j"}}}}`, `{"agents": {"claude": {"judge": {"model": "pj", "effort": "low"}}}}`, agent.AgentClaude, "pj", "low"},
		{"an explicit empty effort stays empty",
			`{"agents": {"claude": {"judge": {"effort": ""}}}}`, `{}`, agent.AgentClaude, "sonnet", ""},
		{"an empty worker model gives no model",
			`{"agents": {"claude": {"model": ""}}}`, `{}`, agent.AgentClaude, "", "medium"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			global, err := config.Parse([]byte(tc.global))
			if err != nil {
				t.Fatal(err)
			}
			pf, err := config.ParseProjectFile([]byte(tc.project))
			if err != nil {
				t.Fatal(err)
			}
			model, effort := ResolveJudge(global.WithProject(pf).Agents, tc.agent)
			if model != tc.wantModel || effort != tc.wantEffort {
				t.Errorf("ResolveJudge = %q, %q; want %q, %q", model, effort, tc.wantModel, tc.wantEffort)
			}
		})
	}
}
