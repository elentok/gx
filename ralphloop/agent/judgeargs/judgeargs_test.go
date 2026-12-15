package judgeargs

import (
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/ralphloop/agent"
)

func TestJudgeArgs_LocksTheJudgeDownToItsGxTools(t *testing.T) {
	t.Parallel()
	args := JudgeArgs(agent.JudgeLaunch{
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
	args := JudgeArgs(agent.JudgeLaunch{Exe: "gx"})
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
	args, err := CodexJudgeArgs(agent.JudgeLaunch{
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
