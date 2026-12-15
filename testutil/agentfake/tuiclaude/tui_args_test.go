package tuiclaude

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/agent/judgeargs"
	. "github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/transcript"
)

const argPrompt = "judge this assignment"

// judgeLaunchArgs puts the prompt where the PTY runner does: ahead of the
// extra flags.
func judgeLaunchArgs() []string {
	judge := judgeargs.JudgeArgs(agent.JudgeLaunch{Exe: "gx", Judge: "j", FollowUp: "gx:epic/01", Socket: "s", Model: "opus", Effort: "high"})
	return append([]string{"--session-id", "sess-1", "--permission-mode", "auto", argPrompt}, judge...)
}

func TestParseTUIArgs_AcceptsAJudgeLaunch(t *testing.T) {
	opts, err := parseTUIArgs(judgeLaunchArgs())
	if err != nil {
		t.Fatalf("parseTUIArgs: %v", err)
	}
	// --model follows the prompt, so it shows the parse went on past it.
	if opts.prompt != argPrompt || opts.model != ResolveClaudeModel("opus") {
		t.Errorf("prompt = %q, model = %q", opts.prompt, opts.model)
	}
}

func TestParseTUIArgs_RejectsASecondPrompt(t *testing.T) {
	args := append(slices.Clone(tuiLaunchArgs), "one", "two")
	if _, err := parseTUIArgs(args); err == nil {
		t.Fatal("parseTUIArgs accepted two positional prompts")
	}
}

func TestTUIClaude_PositionalPromptRunsOnce(t *testing.T) {
	for _, tc := range []struct {
		name  string
		trust bool
	}{{"at launch", false}, {"after the trust dialog", true}} {
		t.Run(tc.name, func(t *testing.T) {
			var env []string
			if tc.trust {
				env = []string{TUITrustEnv + "=1"}
			}
			f := startTUIFake(t, append(slices.Clone(tuiLaunchArgs), argPrompt), env...)
			if tc.trust {
				f.waitScreen("❯ No, exit")
				f.typeLine("\x1b[B")
			}
			f.waitFor("a status", func() bool { return f.pidFile()["status"] != nil })
			// The input loop takes this only after the session has started.
			f.control(Control{Action: ActionBackground})

			if got := f.pidFile()["status"]; got != StatusBusy {
				t.Errorf("status = %v, want %v", got, StatusBusy)
			}
			path := transcript.PathIn(f.home, f.pidFile()["cwd"].(string), "sess-1")
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("transcript: %v", err)
			}
			// The sync control writes records of its own, so count the prompt's.
			if n := strings.Count(string(raw), `"content":"`+argPrompt); n != 1 {
				t.Errorf("prompt records = %d, want 1: %s", n, raw)
			}
		})
	}
}
