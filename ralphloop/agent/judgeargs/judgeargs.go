// Package judgeargs builds the launch argument lists of a Judge. It is split
// from ralphloop/agent so that package stays free of harness and the judges
// wire package.
package judgeargs

import (
	"encoding/json"
	"strings"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/wire/judges"
)

// judgeServer is the name of the MCP server that gives a Judge its gx tools.
const judgeServer = "gx_judge"

// JudgeArgs is the whole Claude argument list of a Judge: it reads its
// checkout and calls its gx tools, and nothing else. It carries nothing of a
// loop agent's, so launch it with agentrunner.StartOptions.OwnArgs.
func JudgeArgs(l agent.JudgeLaunch) []string {
	// A map of strings and bools always marshals.
	mcp, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{judgeServer: map[string]any{
		"type":    "stdio",
		"command": l.Exe,
		"args":    serverArgs(l),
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
func CodexJudgeArgs(l agent.JudgeLaunch) ([]string, error) {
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
			Args: serverArgs(l), Tools: judgeTools(), Env: env,
		},
	})
}

// serverArgs are the gx arguments that serve this Judge's tools.
func serverArgs(l agent.JudgeLaunch) []string {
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
