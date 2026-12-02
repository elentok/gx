package codex

import (
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil/agentfake"
)

const argPrompt = "judge this assignment"

// judgeLaunchArgs is a judge's launch without its prompt: repeated --disable
// flags and none of --approve-for-me.
var judgeLaunchArgs = []string{
	"-c", "check_for_update_on_startup=false",
	"--dangerously-bypass-hook-trust",
	"--no-daemon",
	"--disable", "apps",
	"--disable", "plugins",
	"--model", "gpt-6",
}

func TestParseCodexArgs_TakesDisableFlagsAndOnePrompt(t *testing.T) {
	opts, err := parseCodexArgs(append(slices.Clone(judgeLaunchArgs), argPrompt))
	if err != nil || opts.prompt != argPrompt || opts.model != "gpt-6" {
		t.Errorf("prompt = %q, model = %q, err = %v", opts.prompt, opts.model, err)
	}
}

func TestParseCodexArgs_ReadsTheJudgeServer(t *testing.T) {
	server := `{command="/bin/gx",args=["judge-mcp","--judge","p:one-offs/01"],required=true,env={"XDG_DATA_HOME"="/data"}}`
	opts, err := parseCodexArgs(append(slices.Clone(judgeLaunchArgs), "-c", "mcp_servers.gx_judge="+server, argPrompt))
	if err != nil || opts.judge == nil {
		t.Fatalf("judge = %v, err = %v", opts.judge, err)
	}
	if got := opts.judge; got.Command != "/bin/gx" || !slices.Equal(got.Args, []string{"judge-mcp", "--judge", "p:one-offs/01"}) || !slices.Equal(got.Env, []string{"XDG_DATA_HOME=/data"}) {
		t.Errorf("judge server = %+v", got)
	}
}

func TestParseCodexArgs_RejectsASecondPrompt(t *testing.T) {
	_, err := parseCodexArgs(append(slices.Clone(judgeLaunchArgs), argPrompt, "another"))
	if err == nil || !strings.Contains(err.Error(), `unexpected argument "another"`) {
		t.Errorf("err = %v, want the second prompt rejected", err)
	}
}

func TestCodex_PromptArgumentRunsOnceWhenIdle(t *testing.T) {
	for _, tc := range []struct{ name, id, dialogEnv string }{
		{name: "at start", id: "arg-1"},
		{name: "after a startup dialog", id: "arg-2", dialogEnv: CodexTrustEnv},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.dialogEnv != "" {
				t.Setenv(tc.dialogEnv, "1")
			}
			home := t.TempDir()
			p := startCodex(t, home, tc.id, append(slices.Clone(judgeLaunchArgs), argPrompt)...)
			if tc.dialogEnv != "" {
				p.waitOut(CodexTrustDialog)
				if raw := string(mustRead(t, rolloutFiles(t, home)[0])); strings.Contains(raw, argPrompt) {
					t.Fatalf("prompt submitted under the dialog: %s", raw)
				}
				p.write("\r")
			}
			p.waitOut("state=idle")
			// The fake submits before it reads the next control, so the exit follows it.
			if err := agentfake.SendProgramControl(p.id, agentfake.Control{Action: agentfake.ActionExit}); err != nil {
				t.Fatal(err)
			}
			if err := <-p.done; err != nil {
				t.Fatalf("fakecodex: %v\n%s", err, p.out.String())
			}

			raw := string(mustRead(t, rolloutFiles(t, home)[0]))
			record := `"content":[{"text":"` + argPrompt + `","type":"input_text"}],"role":"user"`
			if n := strings.Count(raw, record); n != 1 {
				t.Errorf("user records = %d, want 1: %s", n, raw)
			}
			if n := strings.Count(raw, `"type":"task_started"`); n != 1 {
				t.Errorf("turns = %d, want 1: %s", n, raw)
			}
		})
	}
}
