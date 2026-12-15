package agentargs

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/internal/launchtest"
)

const launchSettings = `{"disableClaudeAiConnectors":true,"editorMode":"normal","hooks":{"PreToolUse":[{"hooks":[{"command":"gx agent guard-bash","type":"command"}],"matcher":"Bash"}]},"skillListingBudgetFraction":0.0001,"skillListingMaxDescChars":1,"syncClaudeAiSkills":false}`

// notARepo is a cwd git cannot read, so AgentArgs adds no git roots.
const notARepo = "/nonexistent/not-a-repo"

var codexTestRoots = []string{"scratch", filepath.Join("scratch", "epic")}

func TestAgentArgs_ModelAndEffort(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		agent  agent.AgentKind
		model  string
		effort string
		want   []string
	}{
		{
			name:  "claude both empty unchanged",
			agent: agent.AgentClaude,
			want:  []string{"--permission-mode", "auto", "--settings", launchSettings, "--disallowedTools", loopDisallowedTools, "--append-system-prompt-file", harness.GXSystemPromptFile()},
		},
		{
			name:   "claude both set",
			agent:  agent.AgentClaude,
			model:  "sonnet",
			effort: "medium",
			want:   []string{"--permission-mode", "auto", "--settings", launchSettings, "--disallowedTools", loopDisallowedTools, "--append-system-prompt-file", harness.GXSystemPromptFile(), "--model", "sonnet", "--effort", "medium"},
		},
		{
			name:  "claude model only",
			agent: agent.AgentClaude,
			model: "sonnet",
			want:  []string{"--permission-mode", "auto", "--settings", launchSettings, "--disallowedTools", loopDisallowedTools, "--append-system-prompt-file", harness.GXSystemPromptFile(), "--model", "sonnet"},
		},
		{
			name:   "claude effort only",
			agent:  agent.AgentClaude,
			effort: "medium",
			want:   []string{"--permission-mode", "auto", "--settings", launchSettings, "--disallowedTools", loopDisallowedTools, "--append-system-prompt-file", harness.GXSystemPromptFile(), "--effort", "medium"},
		},
		{
			name:  "codex both empty unchanged",
			agent: agent.AgentCodex,
			want:  harness.CodexArgs(harness.CodexArgsInput{WritableRoots: codexTestRoots}),
		},
		{
			name:   "codex both set",
			agent:  agent.AgentCodex,
			model:  "gpt-5.6-sol",
			effort: "medium",
			want:   harness.CodexArgs(harness.CodexArgsInput{Model: "gpt-5.6-sol", Effort: "medium", WritableRoots: codexTestRoots}),
		},
		{
			name:  "codex model only",
			agent: agent.AgentCodex,
			model: "gpt-5.6-sol",
			want:  harness.CodexArgs(harness.CodexArgsInput{Model: "gpt-5.6-sol", WritableRoots: codexTestRoots}),
		},
		{
			name:   "codex effort only",
			agent:  agent.AgentCodex,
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
	args := AgentArgs(agent.AgentClaude, notARepo, "scratch", "epic", "", "", false)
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
	base := AgentArgs(agent.AgentClaude, notARepo, "scratch", "epic", "", "", false)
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
	args := AgentArgs(agent.AgentCodex, notARepo, "scratch", "epic", "", "", false)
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
