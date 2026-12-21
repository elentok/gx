// Package agentargs builds the launch argument list of a loop agent. It is
// split from ralphloop/agent so that package stays free of harness and
// agentrunner.
package agentargs

import (
	"path/filepath"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/agent"
)

// claudeGuardSettings blocks shell file edits and saves context by disabling
// synced claude.ai skills and connectors. The listing cap and budget together
// keep skill names available without including descriptions.
const claudeGuardSettings = `{"syncClaudeAiSkills":false,"disableClaudeAiConnectors":true,` +
	`"skillListingMaxDescChars":1,"skillListingBudgetFraction":0.0001,` +
	`"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"` + harness.ClaudeGuardBashCommand + `"}]}]}}`

// loopDisallowedTools is LoopDisallowedTools plus tools a loop agent never
// uses. Banning them also drops their names from the deferred-tool list.
const loopDisallowedTools = agentrunner.LoopDisallowedTools + ",CronCreate,CronDelete,CronList,RemoteTrigger,EnterWorktree,ExitWorktree" +
	",ReportFindings,ListAgents,Agent(Plan),Agent(claude-code-guide),Agent(statusline-setup)"

// LaunchOptions is the input of AgentArgs. CodexPassEnv is for Codex alone. Cwd
// is the agent's worktree; ExtraDirs are further writable dirs for a Codex
// sandbox. Claude ignores all three.
type LaunchOptions struct {
	Kind                                     agent.AgentKind
	Cwd, ScratchDir, EpicName, Model, Effort string
	CodexPassEnv                             bool
	ExtraDirs                                []string
}

// AgentArgs is the launch argument list for opts.Kind.
func AgentArgs(opts LaunchOptions) []string {
	model, effort := opts.Model, opts.Effort
	if opts.Kind == agent.AgentCodex {
		extra := append([]string{opts.ScratchDir, filepath.Join(opts.ScratchDir, opts.EpicName)}, opts.ExtraDirs...)
		return harness.CodexArgs(harness.CodexArgsInput{
			Model: model, Effort: effort,
			WritableRoots: harness.CodexWritableRoots(opts.Cwd, extra...),
			PassEnv:       opts.CodexPassEnv,
		})
	}
	args := []string{
		"--permission-mode", "auto", "--settings", claudeGuardSettings,
		"--disallowedTools", loopDisallowedTools,
	}
	// a runner may type the launch command into a shell, so keep it short: the
	// prompt goes in a file when one can be written.
	if f := harness.GXSystemPromptFile(); f != "" {
		args = append(args, "--append-system-prompt-file", f)
	} else {
		args = append(args, "--append-system-prompt", harness.GXLoopPrompt)
	}
	if model != "" {
		args = append(args, "--model", model)
	}
	if effort != "" {
		args = append(args, "--effort", effort)
	}
	// the runner launches claude from these args itself, so the editor mode goes in here.
	return harness.MergeClaudeSettings(args)
}
