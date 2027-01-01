package agent

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
)

// execute runs the package's commands under a mini root, like the real one.
func execute(t *testing.T, args []string, d Deps) error {
	t.Helper()
	return cmdtest.Run(t, d.Env, args, New(d), NewAgents(d), NewDesigns(d), NewHolder())
}

func agentTestDeps(stdout *bytes.Buffer, env map[string]string) Deps {
	return Deps{
		Env: cmdbase.Env{
			Stdout: stdout,
			Stderr: bytes.NewBuffer(nil),
			Getwd:  func() (string, error) { return "/repo", nil },
			Getenv: func(key string) string { return env[key] },
		},
		ReadClaudeOccupancy: func(cwd, sessionID string) (int, bool, error) {
			return 0, false, errors.New("readClaudeOccupancy not stubbed")
		},
		VerifyCodexSession: func(cwd, sessionID string) (bool, error) {
			return false, errors.New("verifyCodexSession not stubbed")
		},
		ReadCodexContext: func(cwd, sessionID string) (int, bool, error) {
			return 0, false, errors.New("readCodexContext not stubbed")
		},
		ReadFirstContext: func(agent, cwd, sessionID string) (int, bool, error) {
			return 0, false, nil
		},
	}
}

func TestExecute_AgentContextWindow_ClaudeSessionDetected(t *testing.T) {
	t.Parallel()
	var stdout bytes.Buffer
	d := agentTestDeps(&stdout, map[string]string{"CLAUDE_CODE_SESSION_ID": "sess-1"})
	d.ReadClaudeOccupancy = func(cwd, sessionID string) (int, bool, error) {
		if cwd != "/repo" || sessionID != "sess-1" {
			t.Errorf("readClaudeOccupancy(%q, %q), want (/repo, sess-1)", cwd, sessionID)
		}
		return 62345, true, nil
	}
	d.ReadFirstContext = func(agent, cwd, sessionID string) (int, bool, error) {
		if agent != "claude" || cwd != "/repo" || sessionID != "sess-1" {
			t.Errorf("readFirstContext(%q, %q, %q), want (claude, /repo, sess-1)", agent, cwd, sessionID)
		}
		return 40000, true, nil
	}

	if err := execute(t, []string{"agent", "context-window"}, d); err != nil {
		t.Fatalf("execute: %v", err)
	}
	want := "total=62345 prefix=40000 work=22345 fork=no"
	if got := strings.TrimSpace(stdout.String()); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

func TestExecute_AgentContextWindow_ForkBoundary(t *testing.T) {
	t.Parallel()
	for total, want := range map[int]string{104_999: " fork=no", 105_000: " fork=yes"} {
		var stdout bytes.Buffer
		d := agentTestDeps(&stdout, map[string]string{"CLAUDE_CODE_SESSION_ID": "sess-1"})
		d.ReadClaudeOccupancy = func(cwd, sessionID string) (int, bool, error) {
			return total, true, nil
		}

		if err := execute(t, []string{"agent", "context-window"}, d); err != nil {
			t.Fatalf("execute(total=%d): %v", total, err)
		}
		if got := strings.TrimSpace(stdout.String()); !strings.HasSuffix(got, want) {
			t.Errorf("total=%d: stdout = %q, want suffix %q", total, got, want)
		}
	}
}

func TestExecute_AgentContextWindow_CodexSessionDetected(t *testing.T) {
	t.Parallel()
	var stdout bytes.Buffer
	d := agentTestDeps(&stdout, map[string]string{"CODEX_THREAD_ID": "thread-1"})
	d.VerifyCodexSession = func(cwd, sessionID string) (bool, error) {
		return cwd == "/repo" && sessionID == "thread-1", nil
	}
	d.ReadCodexContext = func(cwd, sessionID string) (int, bool, error) {
		return 999, true, nil
	}
	d.ReadFirstContext = func(agent, cwd, sessionID string) (int, bool, error) {
		if agent != "codex" || sessionID != "thread-1" {
			t.Errorf("readFirstContext(%q, _, %q), want (codex, _, thread-1)", agent, sessionID)
		}
		// Above the total, as after a compaction: work must not go negative.
		return 2000, true, nil
	}

	if err := execute(t, []string{"agent", "context-window"}, d); err != nil {
		t.Fatalf("execute: %v", err)
	}
	want := "total=999 prefix=2000 work=0 fork=no"
	if got := strings.TrimSpace(stdout.String()); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

func TestExecute_AgentContextWindow_NoFirstCallUsageUsesFallback(t *testing.T) {
	t.Parallel()
	var stdout bytes.Buffer
	d := agentTestDeps(&stdout, map[string]string{"CLAUDE_CODE_SESSION_ID": "sess-1"})
	d.ReadClaudeOccupancy = func(cwd, sessionID string) (int, bool, error) {
		return 90000, true, nil
	}

	if err := execute(t, []string{"agent", "context-window"}, d); err != nil {
		t.Fatalf("execute: %v", err)
	}
	want := "total=90000 prefix=~48000 work=~42000 fork=no"
	if got := strings.TrimSpace(stdout.String()); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

func TestExecute_AgentContextWindow_NeitherProviderFails(t *testing.T) {
	t.Parallel()
	var stdout bytes.Buffer
	d := agentTestDeps(&stdout, map[string]string{})

	err := execute(t, []string{"agent", "context-window"}, d)
	if err == nil {
		t.Fatal("expected error when no session env var is set, got nil")
	}
	if !strings.Contains(err.Error(), "no agent session detected") {
		t.Errorf("error = %q, want it to mention no session detected", err.Error())
	}
}

func TestExecute_AgentContextWindow_BothProvidersAmbiguous(t *testing.T) {
	t.Parallel()
	var stdout bytes.Buffer
	d := agentTestDeps(&stdout, map[string]string{
		"CLAUDE_CODE_SESSION_ID": "sess-1",
		"CODEX_THREAD_ID":        "thread-1",
	})

	err := execute(t, []string{"agent", "context-window"}, d)
	if err == nil {
		t.Fatal("expected error when both provider env vars are set, got nil")
	}
	if !strings.Contains(err.Error(), "ambiguous") {
		t.Errorf("error = %q, want it to mention ambiguity", err.Error())
	}
}

func TestExecute_AgentContextWindow_IdentityMismatchFails(t *testing.T) {
	t.Parallel()
	var stdout bytes.Buffer
	d := agentTestDeps(&stdout, map[string]string{"CLAUDE_CODE_SESSION_ID": "sess-1"})
	d.ReadClaudeOccupancy = func(cwd, sessionID string) (int, bool, error) {
		return 0, false, nil
	}

	err := execute(t, []string{"agent", "context-window"}, d)
	if err == nil {
		t.Fatal("expected error when the session's transcript can't be found, got nil")
	}
	if !strings.Contains(err.Error(), "no claude transcript found") {
		t.Errorf("error = %q, want it to mention the missing transcript", err.Error())
	}
}

func TestExecute_AgentContextWindow_CodexIdentityMismatchFails(t *testing.T) {
	t.Parallel()
	var stdout bytes.Buffer
	d := agentTestDeps(&stdout, map[string]string{"CODEX_THREAD_ID": "thread-1"})
	d.VerifyCodexSession = func(cwd, sessionID string) (bool, error) {
		return false, nil
	}

	err := execute(t, []string{"agent", "context-window"}, d)
	if err == nil {
		t.Fatal("expected error when codex identity doesn't verify, got nil")
	}
	if !strings.Contains(err.Error(), "no codex session") {
		t.Errorf("error = %q, want it to mention the unverified session", err.Error())
	}
}

func TestExecute_AgentContextWindow_ExplicitOverridesSkipEnv(t *testing.T) {
	t.Parallel()
	var stdout bytes.Buffer
	// Env vars point at a different session than the explicit override, to
	// prove the override wins rather than falling back to auto-detection.
	d := agentTestDeps(&stdout, map[string]string{"CLAUDE_CODE_SESSION_ID": "env-session"})
	d.ReadClaudeOccupancy = func(cwd, sessionID string) (int, bool, error) {
		if cwd != "/other" || sessionID != "explicit-session" {
			t.Errorf("readClaudeOccupancy(%q, %q), want (/other, explicit-session)", cwd, sessionID)
		}
		return 42, true, nil
	}

	err := execute(t, []string{
		"agent", "context-window",
		"--agent", "claude",
		"--session", "explicit-session",
		"--cwd", "/other",
	}, d)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got := strings.TrimSpace(stdout.String()); !strings.HasPrefix(got, "total=42 ") {
		t.Errorf("stdout = %q, want total=42", got)
	}
}

func TestExecute_AgentContextWindow_SessionWithoutAgentFails(t *testing.T) {
	t.Parallel()
	var stdout bytes.Buffer
	d := agentTestDeps(&stdout, map[string]string{})

	err := execute(t, []string{"agent", "context-window", "--session", "sess-1"}, d)
	if err == nil {
		t.Fatal("expected error for --session without --agent, got nil")
	}
	if !strings.Contains(err.Error(), "--session requires --agent") {
		t.Errorf("error = %q, want it to mention --session requires --agent", err.Error())
	}
}

func TestExecute_AgentContextWindow_InvalidAgentFails(t *testing.T) {
	t.Parallel()
	var stdout bytes.Buffer
	d := agentTestDeps(&stdout, map[string]string{})

	err := execute(t, []string{"agent", "context-window", "--agent", "bogus"}, d)
	if err == nil {
		t.Fatal("expected error for an unknown --agent value, got nil")
	}
	if !strings.Contains(err.Error(), `invalid --agent`) {
		t.Errorf("error = %q, want it to mention the invalid --agent value", err.Error())
	}
}
