// Package agent holds the identity of the coding agent behind an iteration,
// its model tiers and its launch arguments. It is a leaf: it imports no other
// ralphloop package.
package agent

import (
	"cmp"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// DefaultSmartZone is the context-token ceiling used when none is configured.
// It backstops the gx-implement skill's own proactive 90K split threshold, so
// a session that misses that threshold still gets paused before it runs away.
const DefaultSmartZone = SmartZoneCeiling

// SmartZoneCeiling is the one context-token ceiling for every model; `gx agent
// context-window --fits` shares it so chaining decisions match the pause point.
const SmartZoneCeiling = 130_000

// ContextLevel names a band of the context-token scale.
type ContextLevel string

const (
	LevelGreen  ContextLevel = "green"
	LevelYellow ContextLevel = "yellow"
	LevelOrange ContextLevel = "orange"
	LevelRed    ContextLevel = "red"
)

const (
	contextYellowFrom = 75_000
	contextOrangeFrom = 100_000
)

// LevelForTokens maps a context-token count to its level; red starts at
// SmartZoneCeiling.
func LevelForTokens(tokens int) ContextLevel {
	switch {
	case tokens < contextYellowFrom:
		return LevelGreen
	case tokens < contextOrangeFrom:
		return LevelYellow
	case tokens < SmartZoneCeiling:
		return LevelOrange
	default:
		return LevelRed
	}
}

// DefaultWorkerSkill is the skill each iteration invokes when none is
// configured.
const DefaultWorkerSkill = "gx-implement"

// codeReviewSkill is the skill launched directly for type: code-review
// tickets instead of the worker skill (see LaunchSkill). It's launched as its
// own fresh /command rather than entered from inside a gx-implement session
// because gx-code-review sets disable-model-invocation: true, which blocks an
// in-session Skill-tool hand-off but not the harness starting a session with
// the command already resolved.
const codeReviewSkill = "gx-code-review"

// VerifySkill is the skill launched for type: verify tickets.
const VerifySkill = "gx-verify-epic"

// PRTextSkill is the skill launched for type: pr-text tickets.
const PRTextSkill = "gx-pr-text"

// CIFixSkill is the skill launched for type: ci-fix tickets.
const CIFixSkill = "gx-ci-fix"

// MergeSkill is the skill launched for type: merge tickets. It carries its
// flag: the prompt appends the ticket address (same form as server/recovery).
const MergeSkill = "gx-merge --ticket"

// LaunchSkill is the skill an iteration on t starts under: workerSkill,
// unless t's type routes it to its own skill.
func LaunchSkill(t tickets.Ticket, workerSkill string) string {
	switch {
	case t.IsCodeReview():
		return codeReviewSkill
	case t.IsVerify():
		return VerifySkill
	case t.Type == string(schema.TypePRText):
		return PRTextSkill
	case t.Type == string(schema.TypeCIFix):
		return CIFixSkill
	case t.Type == string(schema.TypeMerge):
		return MergeSkill
	}
	return workerSkill
}

// AgentKind identifies the coding agent that drives an iteration.
type AgentKind string

const (
	AgentClaude AgentKind = "claude"
	AgentCodex  AgentKind = "codex"
)

// AgentFor maps a harness name to its agent kind: "codex" is Codex, anything
// else reads as Claude.
func AgentFor(harnessName string) AgentKind {
	if harnessName == string(AgentCodex) {
		return AgentCodex
	}
	return AgentClaude
}

func (a AgentKind) valid() bool {
	return a == AgentClaude || a == AgentCodex
}

// ValidateAgentKind reports whether agent names a supported iteration agent.
func ValidateAgentKind(agent AgentKind) error {
	if agent == "" {
		return nil
	}
	if !agent.valid() {
		return fmt.Errorf("invalid agent %q: must be claude or codex", agent)
	}
	return nil
}

// SkillPrompt is the prompt that starts agent on skill for ticketAddr.
func SkillPrompt(agent AgentKind, skill, ticketAddr string) string {
	return harness.SkillCommand(string(agent), skill, ticketAddr)
}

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

// AgentArgs is the launch argument list for agent. codexPassEnv is for Codex alone. cwd is the agent's
// worktree; extraDirs are further writable dirs for a Codex sandbox. Claude
// ignores both.
func AgentArgs(agent AgentKind, cwd, scratchDir, epicName, model, effort string, codexPassEnv bool, extraDirs ...string) []string {
	if agent == AgentCodex {
		extra := append([]string{scratchDir, filepath.Join(scratchDir, epicName)}, extraDirs...)
		return harness.CodexArgs(harness.CodexArgsInput{
			Model: model, Effort: effort,
			WritableRoots: harness.CodexWritableRoots(cwd, extra...),
			PassEnv:       codexPassEnv,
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

// JudgeLaunch names what one Judge's launch is bound to. An empty Model or
// Effort passes no flag.
type JudgeLaunch struct {
	Model, Effort string
	// Exe is the gx executable that serves the Judge's tools.
	Exe             string
	Judge, FollowUp string
	Socket          string
	// Checkout and Env are for Codex alone. Env is what the Judge's tools
	// resolve gx's dirs from; nil is this process's own.
	Checkout string
	Env      []string
}

// judgeServer is the name of the MCP server that gives a Judge its gx tools.
const judgeServer = "gx_judge"

// ShortCacheEnv sets Claude's short prompt cache lifetime for a session and its subagents.
func ShortCacheEnv() []string {
	return []string{
		"CLAUDE_CODE_PROMPT_CACHE_TTL=5m",
		"CLAUDE_CODE_SUBAGENT_PROMPT_CACHE_TTL=5m",
	}
}

// JudgeEnv is what a Claude Judge's launch adds to the environment.
func JudgeEnv() []string {
	// Give the Judge's tools time to start. Its short run uses the short cache lifetime.
	return append([]string{"MCP_TIMEOUT=120000"}, ShortCacheEnv()...)
}

// JudgeArgs is the whole Claude argument list of a Judge: it reads its
// checkout and calls its gx tools, and nothing else. It carries nothing of a
// loop agent's, so launch it with agentrunner.StartOptions.OwnArgs.
func JudgeArgs(l JudgeLaunch) []string {
	// A map of strings and bools always marshals.
	mcp, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{judgeServer: map[string]any{
		"type":    "stdio",
		"command": l.Exe,
		"args":    l.serverArgs(),
		// Without it claude defers the tools behind a search tool the Judge
		// does not have.
		"alwaysLoad": true,
	}}})
	var allowed []string
	for _, tool := range judgeTools() {
		allowed = append(allowed, "mcp__"+judgeServer+"__"+tool)
	}
	args := []string{
		"--restricted", "--strict-mcp-config", "--disable-slash-commands",
		"--tools", "Read,Grep,Glob",
		"--mcp-config", string(mcp),
		"--allowedTools", strings.Join(allowed, ","),
		"--permission-mode", "dontAsk",
	}
	if l.Model != "" {
		args = append(args, "--model", l.Model)
	}
	if l.Effort != "" {
		args = append(args, "--effort", l.Effort)
	}
	// The first prompt waits until the Judge's tools answer, and is blocked when
	// they do not, so a Judge never runs without them.
	settings, _ := json.Marshal(map[string]any{"hooks": map[string]any{"UserPromptSubmit": []any{
		map[string]any{"hooks": []any{map[string]any{
			"type": "mcp_tool", "server": judgeServer, "tool": "gx_ready",
			"timeout": 130, "onFailure": "block",
		}}},
	}}})
	// --disallowedTools takes a list, so it goes last. --settings holds the
	// merged settings' place ahead of it.
	args = append(args, "--settings", string(settings),
		"--disallowedTools", strings.Join(denyOtherMCP(judgeServer), ","))
	return harness.MergeClaudeSettings(args)
}

// CodexJudgeArgs is JudgeArgs for Codex. Launch it with
// harness.LaunchOptions.OwnArgs.
func CodexJudgeArgs(l JudgeLaunch) ([]string, error) {
	// The Judge's tools are a gx process, which finds gx's dirs through these.
	var env []string
	for _, key := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME"} {
		if v := harness.LookupEnv(l.Env, key); v != "" {
			env = append(env, key+"="+v)
		}
	}
	return harness.CodexJudgeArgs(harness.CodexJudgeInput{
		Model: l.Model, Effort: l.Effort, Checkout: l.Checkout,
		Server: harness.CodexMCPServer{
			Name: judgeServer, Command: l.Exe,
			Args: l.serverArgs(), Tools: judgeTools(), Env: env,
		},
	})
}

// serverArgs are the gx arguments that serve this Judge's tools.
func (l JudgeLaunch) serverArgs() []string {
	return []string{"judge-mcp", "--judge", l.Judge, "--follow-up", l.FollowUp, "--socket", l.Socket}
}

// judgeTools are the gx tools a Judge may call.
func judgeTools() []string {
	return []string{judges.ToolReadAssignment, judges.ToolSubmitResult, judges.ToolOpenTicket, judges.ToolGitHistory}
}

// denyOtherMCP is the deny rules that match every MCP tool except those of
// server. A rule allows only a "*" wildcard, so they spell out "differs from
// the server's prefix at position i" for each character a tool name can hold.
func denyOtherMCP(server string) []string {
	const nameChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-"
	prefix := server + "__"
	var rules []string
	for i := range len(prefix) {
		for _, c := range nameChars {
			if byte(c) != prefix[i] {
				rules = append(rules, "mcp__"+prefix[:i]+string(c)+"*")
			}
		}
	}
	return rules
}

// Tier names one of the three model/effort pairs configured per agent.
type Tier string

const (
	TierLight     Tier = "light"
	TierWorker    Tier = "worker"
	TierStrongest Tier = "strongest"
)

// AllTiers lists every tier, in picker order.
var AllTiers = []Tier{TierLight, TierWorker, TierStrongest}

// Valid reports whether t is one of AllTiers.
func (t Tier) Valid() bool { return slices.Contains(AllTiers, t) }

// ResolveTier is the one place that turns (agent, tier) into the model and
// effort to pass. An empty result means "pass no flag".
func ResolveTier(agents config.AgentsConfig, agent AgentKind, tier Tier) (model, effort string) {
	ac := agents.Claude
	if agent == AgentCodex {
		ac = agents.Codex
	}
	switch tier {
	case TierLight:
		return ac.Light.Model, ac.Light.Effort
	case TierStrongest:
		return ac.Strongest.Model, ac.Strongest.Effort
	}
	return ac.Model, ac.Effort
}

// ResolveJudge is ResolveTier for the judge. An unset judge model follows the
// worker model, while the effort never follows the worker effort.
func ResolveJudge(agents config.AgentsConfig, kind AgentKind) (model, effort string) {
	ac := agents.Claude
	if kind == AgentCodex {
		ac = agents.Codex
	}
	return cmp.Or(ac.Judge.Model, ac.Model), ac.Judge.Effort
}
