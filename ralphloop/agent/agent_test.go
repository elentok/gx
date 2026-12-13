package agent

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/internal/launchtest"
	"github.com/elentok/gx/tickets"
)

func TestLaunchSkill_CIFixTicketsRunGxCIFix(t *testing.T) {
	if got := LaunchSkill(tickets.Ticket{Type: "ci-fix"}, DefaultWorkerSkill); got != "gx-ci-fix" {
		t.Fatalf("LaunchSkill(ci-fix) = %q, want gx-ci-fix", got)
	}
}

func TestLaunchSkill_MergeTicketsRunGxMerge(t *testing.T) {
	if got := LaunchSkill(tickets.Ticket{Type: "merge"}, DefaultWorkerSkill); got != "gx-merge --ticket" {
		t.Fatalf("LaunchSkill(merge) = %q, want gx-merge --ticket", got)
	}
}

func TestLaunchSkill_PRTextTicketsRunGxPRText(t *testing.T) {
	if got := LaunchSkill(tickets.Ticket{Type: "pr-text"}, DefaultWorkerSkill); got != "gx-pr-text" {
		t.Fatalf("LaunchSkill(pr-text) = %q, want gx-pr-text", got)
	}
	if got := LaunchSkill(tickets.Ticket{Type: "implement"}, DefaultWorkerSkill); got != DefaultWorkerSkill {
		t.Fatalf("LaunchSkill(implement) = %q, want the worker skill", got)
	}
}

func TestSkillPrompt_MatchesTheHarnessSkillCommand(t *testing.T) {
	t.Parallel()
	for _, agent := range []AgentKind{AgentClaude, AgentCodex, "fake"} {
		for _, addr := range []string{"", "gx:epic/01"} {
			want := harness.SkillCommand(string(agent), "gx-implement", addr)
			if got := SkillPrompt(agent, "gx-implement", addr); got != want {
				t.Errorf("SkillPrompt(%q, %q) = %q, want %q", agent, addr, got, want)
			}
		}
	}
	if got := SkillPrompt(AgentCodex, "gx-implement", "gx:epic/01"); got != "$gx-implement gx:epic/01" {
		t.Errorf("codex prompt = %q", got)
	}
}

const launchSettings = `{"disableClaudeAiConnectors":true,"editorMode":"normal","hooks":{"PreToolUse":[{"hooks":[{"command":"gx agent guard-bash","type":"command"}],"matcher":"Bash"}]},"skillListingBudgetFraction":0.0001,"skillListingMaxDescChars":1,"syncClaudeAiSkills":false}`

// notARepo is a cwd git cannot read, so AgentArgs adds no git roots.
const notARepo = "/nonexistent/not-a-repo"

var codexTestRoots = []string{"scratch", filepath.Join("scratch", "epic")}

func TestAgentArgs_ModelAndEffort(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		agent  AgentKind
		model  string
		effort string
		want   []string
	}{
		{
			name:  "claude both empty unchanged",
			agent: AgentClaude,
			want:  []string{"--permission-mode", "auto", "--settings", launchSettings, "--disallowedTools", loopDisallowedTools, "--append-system-prompt-file", harness.GXSystemPromptFile()},
		},
		{
			name:   "claude both set",
			agent:  AgentClaude,
			model:  "sonnet",
			effort: "medium",
			want:   []string{"--permission-mode", "auto", "--settings", launchSettings, "--disallowedTools", loopDisallowedTools, "--append-system-prompt-file", harness.GXSystemPromptFile(), "--model", "sonnet", "--effort", "medium"},
		},
		{
			name:  "claude model only",
			agent: AgentClaude,
			model: "sonnet",
			want:  []string{"--permission-mode", "auto", "--settings", launchSettings, "--disallowedTools", loopDisallowedTools, "--append-system-prompt-file", harness.GXSystemPromptFile(), "--model", "sonnet"},
		},
		{
			name:   "claude effort only",
			agent:  AgentClaude,
			effort: "medium",
			want:   []string{"--permission-mode", "auto", "--settings", launchSettings, "--disallowedTools", loopDisallowedTools, "--append-system-prompt-file", harness.GXSystemPromptFile(), "--effort", "medium"},
		},
		{
			name:  "codex both empty unchanged",
			agent: AgentCodex,
			want:  harness.CodexArgs(harness.CodexArgsInput{WritableRoots: codexTestRoots}),
		},
		{
			name:   "codex both set",
			agent:  AgentCodex,
			model:  "gpt-5.6-sol",
			effort: "medium",
			want:   harness.CodexArgs(harness.CodexArgsInput{Model: "gpt-5.6-sol", Effort: "medium", WritableRoots: codexTestRoots}),
		},
		{
			name:  "codex model only",
			agent: AgentCodex,
			model: "gpt-5.6-sol",
			want:  harness.CodexArgs(harness.CodexArgsInput{Model: "gpt-5.6-sol", WritableRoots: codexTestRoots}),
		},
		{
			name:   "codex effort only",
			agent:  AgentCodex,
			effort: "medium",
			want:   harness.CodexArgs(harness.CodexArgsInput{Effort: "medium", WritableRoots: codexTestRoots}),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := AgentArgs(tc.agent, notARepo, "scratch", "epic", tc.model, tc.effort, false)
			if !slices.Equal(got, tc.want) {
				t.Errorf("AgentArgs() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAgentArgs_QueuedLaunchStartsLean(t *testing.T) {
	t.Parallel()
	args := AgentArgs(AgentClaude, notARepo, "scratch", "epic", "", "", false)
	launchtest.AssertLeanSettings(t, args)
	denied := launchtest.AssertQueuedDenials(t, args)
	for _, tool := range []string{"AskUserQuestion", "EnterPlanMode", "ExitPlanMode"} {
		if !slices.Contains(denied, tool) {
			t.Errorf("disallowed tools %v missing %s", denied, tool)
		}
	}
	launchtest.AssertPermittedAgents(t, denied)
}

func TestAgentArgs_LeanSettingsSurviveBothRunners(t *testing.T) {
	t.Parallel()
	base := AgentArgs(AgentClaude, notARepo, "scratch", "epic", "", "", false)
	t.Run("headless", func(t *testing.T) {
		launchtest.AssertLeanSettings(t, base)
	})
	t.Run("pty", func(t *testing.T) {
		h, err := harness.Lookup(harness.Claude)
		if err != nil {
			t.Fatal(err)
		}
		const ptySettings = `{"tui":"default","syncClaudeAiSkills":false,"statusLine":{"type":"command","command":"gx claude statusline --agent-dir scratch"}}`
		cmd := h.Launch(harness.LaunchOptions{SessionID: "s", Args: append([]string{"--settings", ptySettings}, base...)})
		if tui := launchtest.AssertLeanSettings(t, cmd.Args); tui != "default" {
			t.Errorf("tui = %q, want default", tui)
		}
		denied := launchtest.AssertQueuedDenials(t, cmd.Args)
		if !slices.Contains(denied, "Artifact") {
			t.Errorf("disallowed tools %v missing Artifact", denied)
		}
	})
}

// Every Queue agent launch (conflict and doctor agents included) keeps the
// Codex question guard and never turns the question tool on.
func TestAgentArgs_CodexKeepsTheQuestionGuard(t *testing.T) {
	t.Parallel()
	args := AgentArgs(AgentCodex, notARepo, "scratch", "epic", "", "", false)
	if slices.Contains(args, harness.CodexQuestionToolFlag) {
		t.Errorf("args = %v, want no question tool flag", args)
	}
	if !slices.Contains(args, "--no-daemon") {
		t.Errorf("args = %v, want --no-daemon", args)
	}
	if !slices.ContainsFunc(args, func(a string) bool {
		return strings.HasPrefix(a, "hooks.PreToolUse=") && strings.Contains(a, harness.CodexQuestionTool)
	}) {
		t.Errorf("args = %v, want the question guard hook", args)
	}
}

func TestResolveTier(t *testing.T) {
	agents := config.DefaultAgentsConfig()
	agents.Codex.Light.Effort = ""

	for _, tc := range []struct {
		name         string
		agent        AgentKind
		tier         Tier
		wantModel    string
		wantEffort   string
		wantFlagTail []string
	}{
		{"claude light has no effort", AgentClaude, TierLight, "haiku", "", []string{"--model", "haiku"}},
		{"claude worker", AgentClaude, TierWorker, "sonnet", "medium", []string{"--model", "sonnet", "--effort", "medium"}},
		{"claude strongest", AgentClaude, TierStrongest, "opus", "high", []string{"--model", "opus", "--effort", "high"}},
		{"codex light with empty effort", AgentCodex, TierLight, "gpt-6-luna", "", []string{"--model", "gpt-6-luna"}},
		{"codex worker", AgentCodex, TierWorker, "gpt-6.1-sol", "medium", []string{"--model", "gpt-6.1-sol", "-c", `model_reasoning_effort="medium"`}},
		{"codex strongest", AgentCodex, TierStrongest, "gpt-6-astra", "high", []string{"--model", "gpt-6-astra", "-c", `model_reasoning_effort="high"`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model, effort := ResolveTier(agents, tc.agent, tc.tier)
			if model != tc.wantModel || effort != tc.wantEffort {
				t.Fatalf("ResolveTier = %q, %q; want %q, %q", model, effort, tc.wantModel, tc.wantEffort)
			}
			args := AgentArgs(tc.agent, notARepo, "scratch", "epic", model, effort, false)
			if !slices.Equal(args[len(args)-len(tc.wantFlagTail):], tc.wantFlagTail) {
				t.Errorf("args = %v, want tail %v", args, tc.wantFlagTail)
			}
		})
	}

	t.Run("empty model and effort give no flags", func(t *testing.T) {
		empty := config.AgentsConfig{}
		model, effort := ResolveTier(empty, AgentClaude, TierStrongest)
		if model != "" || effort != "" {
			t.Fatalf("ResolveTier = %q, %q; want empty", model, effort)
		}
		args := AgentArgs(AgentClaude, notARepo, "scratch", "epic", model, effort, false)
		if slices.Contains(args, "--model") || slices.Contains(args, "--effort") {
			t.Errorf("args = %v, want no model or effort flag", args)
		}
	})
}

func TestJudgeArgs_LocksTheJudgeDownToItsGxTools(t *testing.T) {
	t.Parallel()
	args := JudgeArgs(JudgeLaunch{
		Model: "sonnet", Effort: "medium", Exe: "/bin/gx",
		Judge: "p:e/01", FollowUp: "p:follow-ups/02", Socket: "/run/gx.sock",
	})

	last := len(args) - 1
	if last < 1 || args[last-1] != "--disallowedTools" {
		t.Fatalf("args = %q, want --disallowedTools and its one value last", args)
	}
	want := []string{
		"--restricted", "--strict-mcp-config", "--disable-slash-commands",
		"--tools", "Read,Grep,Glob",
		"--mcp-config", `{"mcpServers":{"gx_judge":{"alwaysLoad":true,"args":["judge-mcp","--judge","p:e/01",` +
			`"--follow-up","p:follow-ups/02","--socket","/run/gx.sock"],"command":"/bin/gx","type":"stdio"}}}`,
		"--allowedTools", "mcp__gx_judge__read_assignment,mcp__gx_judge__submit_result," +
			"mcp__gx_judge__open_ticket,mcp__gx_judge__git_history",
		"--permission-mode", "dontAsk",
		"--model", "sonnet", "--effort", "medium",
		"--settings", `{"editorMode":"normal","hooks":{"UserPromptSubmit":[{"hooks":[{"onFailure":"block",` +
			`"server":"gx_judge","timeout":130,"tool":"gx_ready","type":"mcp_tool"}]}]}}`,
		"--disallowedTools",
	}
	if !slices.Equal(args[:last], want) {
		t.Errorf("args = %q\nwant %q", args[:last], want)
	}

	rules := strings.Split(args[last], ",")
	// One rule per position of "gx_judge__" and per other tool name character.
	if len(rules) != 630 {
		t.Errorf("deny rules = %d, want 630", len(rules))
	}
	denied := func(tool string) bool {
		return slices.ContainsFunc(rules, func(rule string) bool {
			prefix, ok := strings.CutSuffix(rule, "*")
			return ok && strings.HasPrefix(tool, prefix)
		})
	}
	for _, tool := range []string{
		"mcp__plugin_context7_context7__query-docs", "mcp__ide__getDiagnostics",
		"mcp__gx__open", "mcp__gx_judgex__read_assignment", "mcp__gx_judge_2__read_assignment",
	} {
		if !denied(tool) {
			t.Errorf("%s is not denied", tool)
		}
	}
	for _, tool := range []string{"read_assignment", "submit_result", "open_ticket", "git_history", "gx_ready"} {
		if denied("mcp__gx_judge__" + tool) {
			t.Errorf("the gx_judge tool %s is denied", tool)
		}
	}
}

func TestJudgeArgs_EmptyModelAndEffortPassNoFlag(t *testing.T) {
	t.Parallel()
	args := JudgeArgs(JudgeLaunch{Exe: "gx"})
	if !slices.Contains(args, "--restricted") {
		t.Fatalf("args = %q, want the Judge flags", args)
	}
	for _, flag := range []string{"--model", "--effort"} {
		if slices.Contains(args, flag) {
			t.Errorf("args = %q, want no %s", args, flag)
		}
	}
}

func TestCodexJudgeArgs_ServesTheJudgeItsGxTools(t *testing.T) {
	t.Parallel()
	args, err := CodexJudgeArgs(JudgeLaunch{
		Model: "gpt-6.1-sol", Exe: "/bin/gx", Checkout: t.TempDir(),
		Judge: "p:e/01", FollowUp: "p:follow-ups/02", Socket: "/run/gx.sock",
		Env: []string{"HOME=/h", "XDG_CONFIG_HOME=/c", "XDG_DATA_HOME=/d", "XDG_STATE_HOME=/s", "GX_INVESTIGATE_TICKET=p:e/09"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `mcp_servers.gx_judge={command="/bin/gx",args=["judge-mcp","--judge","p:e/01",` +
		`"--follow-up","p:follow-ups/02","--socket","/run/gx.sock"],required=true,startup_timeout_sec=120,` +
		`enabled_tools=["read_assignment","submit_result","open_ticket","git_history"],` +
		`default_tools_approval_mode="approve",omit_tools_from=["deferred","code_mode"],` +
		`env={"XDG_CONFIG_HOME"="/c","XDG_DATA_HOME"="/d","XDG_STATE_HOME"="/s"}}`
	if !slices.Contains(args, want) {
		t.Errorf("args = %q\nwant %s", args, want)
	}
	if i := slices.Index(args, "--model"); i < 0 || args[i+1] != "gpt-6.1-sol" {
		t.Errorf("args = %q, want the model", args)
	}
}

func TestResolveJudge(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, global, project string
		agent                 AgentKind
		wantModel, wantEffort string
	}{
		{"claude default is the worker model", `{}`, `{}`, AgentClaude, "sonnet", "medium"},
		{"codex default is the worker model", `{}`, `{}`, AgentCodex, "gpt-6.1-sol", "medium"},
		{"follows a global worker model, not its effort",
			`{"agents": {"claude": {"model": "g", "effort": "high"}}}`, `{}`, AgentClaude, "g", "medium"},
		{"follows a project worker model",
			`{"agents": {"claude": {"model": "g"}}}`, `{"agents": {"claude": {"model": "p"}}}`, AgentClaude, "p", "medium"},
		{"a global judge model wins over a project worker model",
			`{"agents": {"codex": {"judge": {"model": " j "}}}}`, `{"agents": {"codex": {"model": "p"}}}`, AgentCodex, "j", "medium"},
		{"a project judge pair wins",
			`{"agents": {"claude": {"judge": {"model": "j"}}}}`, `{"agents": {"claude": {"judge": {"model": "pj", "effort": "low"}}}}`, AgentClaude, "pj", "low"},
		{"an explicit empty effort stays empty",
			`{"agents": {"claude": {"judge": {"effort": ""}}}}`, `{}`, AgentClaude, "sonnet", ""},
		{"an empty worker model gives no model",
			`{"agents": {"claude": {"model": ""}}}`, `{}`, AgentClaude, "", "medium"},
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

func TestAgentFor(t *testing.T) {
	for name, want := range map[string]AgentKind{"codex": AgentCodex, "claude": AgentClaude, "": AgentClaude} {
		if got := AgentFor(name); got != want {
			t.Errorf("AgentFor(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestTierValid(t *testing.T) {
	if len(AllTiers) != 3 {
		t.Errorf("AllTiers = %v, want 3 tiers", AllTiers)
	}
	for _, tier := range AllTiers {
		if !tier.Valid() {
			t.Errorf("%q should be valid", tier)
		}
	}
	for _, tier := range []Tier{"", "bogus"} {
		if tier.Valid() {
			t.Errorf("%q should be invalid", tier)
		}
	}
}

func TestLevelForTokens(t *testing.T) {
	t.Parallel()
	cases := []struct {
		tokens int
		want   ContextLevel
	}{
		{0, LevelGreen},
		{74_999, LevelGreen},
		{75_000, LevelYellow},
		{99_999, LevelYellow},
		{100_000, LevelOrange},
		{129_999, LevelOrange},
		{130_000, LevelRed},
	}
	for _, tc := range cases {
		if got := LevelForTokens(tc.tokens); got != tc.want {
			t.Errorf("LevelForTokens(%d) = %q, want %q", tc.tokens, got, tc.want)
		}
	}
}
