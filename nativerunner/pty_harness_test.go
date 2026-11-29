package nativerunner_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/testutil/agentfake"
)

// A start with a registered harness kind runs that harness's command under a
// holder that watches with it: the fake reports ready by OSC 7501 alone, so a
// claude-watching holder would never see the session idle.
func TestPty_StartRunsTheKindsHarness(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	p.Env = ptyTestEnv(t.TempDir(), holder.HolderEnv+"=1", agentfake.ProgramIdleEnv+"=1")
	s, err := p.Start(agentrunner.StartOptions{Label: "e-01", Epic: "e", Cwd: t.TempDir(), Kind: agentfake.HarnessKind})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	p.Stop(s)
}

func TestPty_LaunchCommandPicksTheHarnessFromTheKind(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		kind         agentrunner.Kind
		codex        string
		wantName     string
		wantSettings bool
	}{
		{"empty kind is claude", "", "", "/bin/fake-claude", true},
		{"claude", "claude", "", "/bin/fake-claude", true},
		{"codex on PATH", "codex", "", "codex", false},
		{"codex override", "codex", "/bin/fake-codex", "/bin/fake-codex", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &nativerunner.Pty{Claude: "/bin/fake-claude", Codex: tc.codex}
			cmd, err := nativerunner.LaunchCommand(p, agentrunner.StartOptions{Kind: tc.kind, Args: []string{"--caller-arg"}}, t.TempDir(), "sid")
			if err != nil {
				t.Fatal(err)
			}
			if cmd.Name != tc.wantName {
				t.Errorf("Name = %q, want %q", cmd.Name, tc.wantName)
			}
			if !slices.Contains(cmd.Args, "--caller-arg") {
				t.Errorf("Args = %q, want the caller's args kept", cmd.Args)
			}
			if got := slices.Contains(cmd.Args, "--settings"); got != tc.wantSettings {
				t.Errorf("--settings in Args = %v, want %v: %q", got, tc.wantSettings, cmd.Args)
			}
		})
	}
}

func TestPty_LaunchCommandHasOneSettingsWithNormalEditorMode(t *testing.T) {
	t.Parallel()
	p := &nativerunner.Pty{Claude: "/bin/fake-claude"}
	opts := agentrunner.StartOptions{Args: []string{"--settings", `{"editorMode":"vim","hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"gx agent guard-bash"}]}]}}`}}
	cmd, err := nativerunner.LaunchCommand(p, opts, t.TempDir(), "sid")
	if err != nil {
		t.Fatal(err)
	}
	var values []string
	for i, a := range cmd.Args {
		if a == "--settings" {
			values = append(values, cmd.Args[i+1])
		}
	}
	if len(values) != 1 {
		t.Fatalf("want one --settings, got %q", cmd.Args)
	}
	var s struct {
		EditorMode string         `json:"editorMode"`
		StatusLine map[string]any `json:"statusLine"`
		Hooks      map[string]any `json:"hooks"`
	}
	if err := json.Unmarshal([]byte(values[0]), &s); err != nil {
		t.Fatal(err)
	}
	if s.EditorMode != "normal" || s.StatusLine == nil || !strings.Contains(values[0], "gx agent guard-bash") {
		t.Errorf("settings = %s", values[0])
	}
}

func TestPty_AllowDialogsLaunchLeavesAskUserQuestionOn(t *testing.T) {
	t.Parallel()
	p := &nativerunner.Pty{Claude: "/bin/fake-claude", AllowDialogs: true}
	opts := agentrunner.StartOptions{Args: []string{"--settings", `{"tui":"fullscreen"}`}}
	cmd, err := nativerunner.LaunchCommand(p, opts, t.TempDir(), "sid")
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(cmd.Args, "--append-system-prompt") {
		t.Errorf("Args hold --append-system-prompt: %q", cmd.Args)
	}
	// Only the ban every claude launch gets; the loop's tools stay usable.
	ban := slices.Index(cmd.Args, "--disallowedTools")
	if ban < 0 || cmd.Args[ban+1] != agentrunner.ClaudeDisallowedTools {
		t.Errorf("want only %s banned: %q", agentrunner.ClaudeDisallowedTools, cmd.Args)
	}
	if joined := strings.Join(cmd.Args, " "); !strings.Contains(joined, `"tui":"fullscreen"`) {
		t.Errorf("the caller's tui setting did not win: %q", cmd.Args)
	}
}

func TestPty_LaunchCommandRefusesAnUnknownKind(t *testing.T) {
	t.Parallel()
	if _, err := nativerunner.LaunchCommand(&nativerunner.Pty{}, agentrunner.StartOptions{Kind: "nope"}, t.TempDir(), "sid"); err == nil {
		t.Error("LaunchCommand accepted an unknown kind")
	}
}
