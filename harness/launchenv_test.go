package harness_test

import (
	"slices"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/harness"
)

func TestLaunchEnv_StripsNestedClaudeVarsAndDisablesAutoupdater(t *testing.T) {
	t.Parallel()
	base := []string{
		"PATH=/bin",
		"CLAUDECODE=1",
		"CLAUDE_CODE_ENTRYPOINT=cli",
		"CLAUDE_CODE_CHILD_SESSION=1",
		"CLAUDE_CODE_SESSION_ID=s",
		"CODEX_THREAD_ID=t",
		"GX_AGENT_SESSION=parent",
		"CLAUDE_CONFIG_DIR=/cfg",
		"CLAUDECODE_EXTRA=keep",
	}
	orig := slices.Clone(base)
	got := harness.LaunchEnv(base, []string{"CLAUDECODE=2", "CODEX_THREAD_ID=u", "GX_AGENT_SESSION=caller", "FOO=bar"})
	want := []string{
		"PATH=/bin",
		"CLAUDE_CONFIG_DIR=/cfg",
		"CLAUDECODE_EXTRA=keep",
		"DISABLE_AUTOUPDATER=1",
		"FOO=bar",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("LaunchEnv = %q, want %q", got, want)
	}
	if !slices.Equal(base, orig) {
		t.Fatalf("LaunchEnv modified base: %q", base)
	}
}

func TestHarnessCommands_CarryNoSessionNames(t *testing.T) {
	names := []string{"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_CODE_CHILD_SESSION", "CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID"}
	var extra []string
	for _, n := range names {
		t.Setenv(n, "process")
		extra = append(extra, n+"=caller")
	}
	extra = append(extra, "FOO=bar")
	for _, name := range []agentrunner.Kind{harness.Claude, harness.Codex} {
		h, err := harness.Lookup(name)
		if err != nil {
			t.Fatal(err)
		}
		opts := harness.LaunchOptions{SessionID: "sid", Env: extra}
		resume, _ := h.Resume("cid", opts)
		for what, env := range map[string][]string{"launch": h.Launch(opts).Env, "resume": resume.Env} {
			for _, n := range names {
				if harness.LookupEnv(env, n) != "" {
					t.Errorf("%s %s env carries %s", name, what, n)
				}
			}
			if harness.LookupEnv(env, "FOO") != "bar" || harness.LookupEnv(env, "DISABLE_AUTOUPDATER") != "1" {
				t.Errorf("%s %s env lost FOO or DISABLE_AUTOUPDATER: %q", name, what, env)
			}
		}
	}
}
