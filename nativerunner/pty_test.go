package nativerunner_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/agentrunner/runnertest"
	gxharness "github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/nativerunner/proctable"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/claudeenv"
)

// newPty returns a pty runner whose holder is this test binary and whose
// claude is the TUI fake, with claude's home in a temp dir.
// newPty gives the plain "> " screen (no input box) that the generic pty
// and conformance tests were written against; launchPty turns the input box back on.
func newPty(t *testing.T) *nativerunner.Pty {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := testutil.ShortDir(t)
	t.Cleanup(func() { killAgents(root) })
	p := ptyOn(root, exe)
	p.Env = ptyTestEnv(t.TempDir(), holder.HolderEnv+"=1", agentfake.TUIEnv+"=1", agentfake.TUIPlainScreenEnv+"=1")
	return p
}

// ptyTestEnv is the env a test pty gives its holder: claude's home and no
// config dir, plus the marker entries.
func ptyTestEnv(home string, markers ...string) []string {
	env := []string{"HOME=" + home, "CLAUDE_CONFIG_DIR=", holder.HolderOwnerEnv + "=" + strconv.Itoa(os.Getpid())}
	return append(env, markers...)
}

// ptyHome is the home p gives claude.
func ptyHome(p *nativerunner.Pty) string {
	home, _ := envValue(p.Env, "HOME")
	return home
}

// ptyKeysTyped starts a session on p, prompts it with text and returns every
// key the TUI fake read, and the Prompt error.
func ptyKeysTyped(t *testing.T, p *nativerunner.Pty, text string) (string, error) {
	t.Helper()
	s, err := p.Start(agentrunner.StartOptions{Label: "e-01", Epic: "e", Cwd: t.TempDir(), Kind: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop(s)
	promptErr := p.Prompt(s, text)
	in, err := os.ReadFile(agentfake.TUIInputPath(ptyHome(p), s.SessionID))
	if err != nil {
		t.Fatal(err)
	}
	return string(in), promptErr
}

// Vim mode comes only from the config dir in Pty.Env: a poisoned home next
// to a clean config dir types straight away, and vim mode in the config dir
// runs the vim probe, which types nothing when it cannot find the input.
func TestPty_VimModeComesFromTheConfigDirInEnv(t *testing.T) {
	t.Parallel()
	t.Run("poisoned home, clean config dir", func(t *testing.T) {
		p := newPty(t)
		p.Env = append(claudeenv.In(t.TempDir()), holder.HolderEnv+"=1", agentfake.TUIEnv+"=1")
		in, err := ptyKeysTyped(t, p, "do it")
		if err != nil || in != "do it\r" {
			t.Fatalf("Prompt = %v, keys = %q; want typed with no i", err, in)
		}
	})
	// The launch forces normal mode, so the person's vim files do not make the
	// nudge press `i`.
	t.Run("vim mode in the config dir before launch", func(t *testing.T) {
		p := newPty(t)
		p.Env = append(claudeenv.In(t.TempDir()), holder.HolderEnv+"=1", agentfake.TUIEnv+"=1")
		cfg, _ := envValue(p.Env, "CLAUDE_CONFIG_DIR")
		if err := os.WriteFile(filepath.Join(cfg, ".claude.json"), []byte(`{"editorMode":"vim"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		in, err := ptyKeysTyped(t, p, "do it")
		if err != nil || in != "do it\r" {
			t.Fatalf("Prompt = %v, keys = %q; want typed with no i", err, in)
		}
	})
}

// A /config toggle to vim after launch is probed. The TUI fake is wedged in
// NORMAL, which takes no keys, so the probe sees neither a marker nor a change
// and the result is unknown: the nudge logs it with its caller and a capture of
// the screen, and types nothing.
func TestPty_NudgeAfterVimToggleLogsUnknownWithCaptureAndTypesNothing(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	wedge := "NORMAL:1:" + filepath.Join(t.TempDir(), "launches")
	p.Env = append(claudeenv.In(t.TempDir()), holder.HolderEnv+"=1", agentfake.TUIEnv+"=1", agentfake.TUIVimWedgeEnv+"="+wedge)
	var logs bytes.Buffer
	p.SetLog(slog.New(slog.NewJSONHandler(&logs, nil)))
	s, err := p.Start(agentrunner.StartOptions{Label: "e-01", Epic: "e", Cwd: t.TempDir(), Kind: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop(s)
	cfg, _ := envValue(p.Env, "CLAUDE_CONFIG_DIR")
	if err := os.WriteFile(filepath.Join(cfg, ".claude.json"), []byte(`{"editorMode":"vim"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.Prompt(s, "do it"); !errors.Is(err, claudeui.ErrNotReadyToType) {
		t.Fatalf("Prompt = %v; want ErrNotReadyToType", err)
	}
	if in, err := os.ReadFile(agentfake.TUIInputPath(ptyHome(p), s.SessionID)); err == nil && strings.Contains(string(in), "do it") {
		t.Errorf("keys = %q; the prompt was typed", in)
	}
	got := logs.String()
	for _, want := range []string{`"caller":"pty-nudge"`, "vim probe: unknown", `"screen":`} {
		if !strings.Contains(got, want) {
			t.Errorf("log = %s; want %s", got, want)
		}
	}
}

// With BackgroundTasks nil, a Pty reads the transcript under the HOME in its
// Env, and reports Idle with Background set (or no flag at all without one).
func TestPty_BackgroundTasksFallbackReadsEnvHome(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	cwd := t.TempDir()
	s, err := p.Start(agentrunner.StartOptions{Label: "e-01", Epic: "e", Cwd: cwd, Kind: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop(s)
	ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionBackground, Running: true})

	withHome, noHome := ptyOn(p.Root, p.Claude), ptyOn(p.Root, p.Claude)
	withHome.Env = p.Env
	adopted, probedCwd := ptyOn(p.Root, p.Claude), ""
	adopted.BackgroundTasks = func(_ agentrunner.Session, cwd string) bool { probedCwd = cwd; return true }
	noHome.Env = slices.DeleteFunc(slices.Clone(p.Env), func(kv string) bool { return strings.HasPrefix(kv, "HOME=") })
	for name, tc := range map[string]struct {
		r          *nativerunner.Pty
		background bool
	}{
		"home in Env": {withHome, true},
		"no HOME":     {noHome, false},
	} {
		t.Run(name, func(t *testing.T) {
			r, v, err := tc.r.Reattach("e-01")
			if err != nil || v != nativerunner.VerdictLive {
				t.Fatalf("Reattach = %v, %v; want live", err, v)
			}
			if st, err := tc.r.Status(r); err != nil || st.State != agentrunner.StateIdle || st.Background != tc.background {
				t.Fatalf("Status = %+v, %v; want Idle, Background=%v", st, err, tc.background)
			}
		})
	}
	r, _, err := adopted.Reattach("e-01")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := adopted.Status(r); err != nil || probedCwd != cwd {
		t.Fatalf("adopted session probed cwd %q (err %v), want %q", probedCwd, err, cwd)
	}
}

// A pid file reporting `shell` (idle with a background task) is Idle plus
// Background, so Wait returns and the finish wait does the holding.
func TestPty_ShellStatusIsIdleWithBackground(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	s, err := p.Start(agentrunner.StartOptions{Label: "e-01", Epic: "e", Cwd: t.TempDir(), Kind: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop(s)
	ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionShell})
	// The session starts idle, so poll for the flag the control sets.
	testutil.WaitFor(t, 10*time.Second, "Idle with Background", func() bool {
		st, err := p.Status(s)
		return err == nil && st.State == agentrunner.StateIdle && st.Background
	})
}

// ptyOn returns a fresh pty runner over root, as after a server restart.
func ptyOn(root, exe string) *nativerunner.Pty {
	return &nativerunner.Pty{
		Root:         root,
		Holder:       []string{exe},
		Claude:       exe,
		PollInterval: 10 * time.Millisecond,
		StartTimeout: 10 * time.Second,
		// Long: a delivered prompt never waits for it, and a short one fires the
		// nudge Enter and retype on a slow fake under load. Tests of the nudge
		// set their own.
		PromptGrace: 10 * time.Second,
		N:           300 * time.Millisecond,
	}
}

func TestPty_Conformance(t *testing.T) {
	runnertest.Run(t, func(t *testing.T) runnertest.Harness {
		p := newPty(t)
		const noBox = "the plain-screen fake has no input box, so Deliver reads a slash send as undecided; TestPty_Deliver covers it"
		return runnertest.Harness{
			Runner:   p,
			Skip:     map[string]string{"SlashIdleDeliveredOnce": noBox, "SlashClearReturnsAtOnce": noBox},
			Parallel: true,
			FinishTurn: func(t *testing.T, s agentrunner.Session) {
				ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionFinish})
			},
			// The reason is dropped: the suite answers allow, which only a
			// permission prompt takes.
			Block: func(t *testing.T, s agentrunner.Session, _ string) {
				ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionBlock, WaitingFor: "permission prompt"})
			},
			BlockOnDialog: func(t *testing.T, s agentrunner.Session, permission bool) {
				waitingFor := "input needed"
				if permission {
					waitingFor = "permission prompt"
				}
				ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionBlock, WaitingFor: waitingFor})
			},
			LastPrompt: func(t *testing.T, s agentrunner.Session) string {
				return ptyLastPrompt(t, p, s)
			},
			Received: func(t *testing.T, s agentrunner.Session) string {
				data, err := os.ReadFile(agentfake.TUIInputPath(ptyHome(p), s.SessionID))
				if err != nil {
					t.Fatal(err)
				}
				return string(data)
			},
			OpenDialogOnNextPrompt: func(t *testing.T, s agentrunner.Session) {
				ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionDialog})
			},
			FastTurn: func(t *testing.T, s agentrunner.Session) {
				ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionFast})
			},
			Stall: func(t *testing.T, s agentrunner.Session) {
				// A stalled agent never starts a turn, so a short grace costs no
				// false nudge; the default would wait it out three times over.
				p.PromptGrace = time.Second
				ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionStall})
			},
			BackgroundTask: func(t *testing.T, s agentrunner.Session, running bool) {
				ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionBackground, Running: running})
			},
			Restart: func(t *testing.T) agentrunner.Runner {
				r := ptyOn(p.Root, p.Claude)
				r.Env = p.Env
				entries, err := os.ReadDir(p.Root)
				if err != nil {
					t.Fatal(err)
				}
				for _, e := range entries {
					if _, v, err := r.Reattach(e.Name()); err != nil || v != nativerunner.VerdictLive {
						t.Fatalf("Reattach(%s) = %v, %v; want live", e.Name(), v, err)
					}
				}
				return r
			},
		}
	})
}

// ptyControl sends c to the TUI fake behind s.
func ptyControl(t *testing.T, p *nativerunner.Pty, s agentrunner.Session, c agentfake.Control) {
	t.Helper()
	if err := agentfake.SendTUIControl(ptyHome(p), s.SessionID, c); err != nil {
		t.Fatalf("control %s: %v", c.Action, err)
	}
}

// ptyLastPrompt reads the prompt off the TUI fake's working screen.
func ptyLastPrompt(t *testing.T, p *nativerunner.Pty, s agentrunner.Session) string {
	t.Helper()
	c, err := holder.DialHolder(filepath.Join(p.Root, s.Label))
	if err != nil {
		t.Fatal(err)
	}
	rows, _, err := c.Screen(0)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if prompt, ok := strings.CutPrefix(row, "> "); ok {
			return strings.TrimSpace(prompt)
		}
	}
	return ""
}

// blockedPty starts a pty agent and leaves it on a permission prompt; a
// stalled one keeps the prompt open on Esc.
func blockedPty(t *testing.T, p *nativerunner.Pty, stalled bool) agentrunner.Session {
	t.Helper()
	s, err := p.Start(agentrunner.StartOptions{Label: "e-01", Epic: "e", Cwd: t.TempDir(), Kind: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Stop(s) })
	// Stall goes first: controls arrive in order, so the blocked wait below
	// also confirms the stall landed before any Esc.
	if stalled {
		ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionStall})
	}
	ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionBlock, WaitingFor: "permission prompt"})
	if _, err := p.Wait(s, []agentrunner.State{agentrunner.StateBlocked}, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPty_DenyReasonFallbackOnOlderHolder(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	p.Env = append(p.Env, holder.HolderNoOpsEnv+"=1")
	s := blockedPty(t, p, false)

	if err := p.Answer(s, agentrunner.Answer{Decision: agentrunner.DecisionDeny, Text: "use rg"}); err != nil {
		t.Fatal(err)
	}
	if st, err := p.Status(s); err != nil || st.State != agentrunner.StateWorking {
		t.Fatalf("Status = %+v, %v; want working on the reason", st, err)
	}
	if got := ptyLastPrompt(t, p, s); got != "use rg" {
		t.Fatalf("last prompt = %q, want the reason", got)
	}
}

// A deny that never reaches idle leaves the session died, so the loop's next
// Wait pauses the ticket for a repair.
func TestPty_DenyReasonIdleTimeoutIsSessionDied(t *testing.T) {
	for _, tc := range []struct {
		name  string
		noOps string
	}{
		{"holder op", ""},
		{"fallback", "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := newPty(t)
			p.Env = append(p.Env, holder.HolderDenyTimeoutEnv+"=200ms", holder.HolderNoOpsEnv+"="+tc.noOps)
			s := blockedPty(t, p, true)

			err := p.Answer(s, agentrunner.Answer{Decision: agentrunner.DecisionDeny, Text: "use rg"})
			if !errors.Is(err, agentrunner.ErrSessionDied) {
				t.Fatalf("Answer = %v; want ErrSessionDied", err)
			}
			if _, err := p.Wait(s, []agentrunner.State{agentrunner.StateIdle}, time.Second); !errors.Is(err, agentrunner.ErrSessionDied) {
				t.Fatalf("Wait after a failed deny = %v; want ErrSessionDied", err)
			}
		})
	}
}

func TestPty_StartAnswersTrustDialog(t *testing.T) {
	for _, tc := range []struct {
		name    string
		dropKey string
	}{
		{"first key read", ""},
		{"first key dropped", "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := newPty(t)
			p.Env = append(p.Env, agentfake.TUITrustEnv+"=1", agentfake.TUITrustDropKeyEnv+"="+tc.dropKey)
			s, err := p.Start(agentrunner.StartOptions{Label: "e-01", Epic: "e", Cwd: t.TempDir(), Kind: "claude"})
			if err != nil {
				t.Fatal(err)
			}
			defer p.Stop(s)
			if st, err := p.Status(s); err != nil || st.State != agentrunner.StateIdle {
				t.Errorf("Status = %+v, %v; want idle", st, err)
			}
		})
	}
}

func TestPty_StartFailsFastWhenClaudeExits(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	p.Claude = "false"
	began := time.Now()
	_, err := p.Start(agentrunner.StartOptions{Label: "e-01", Epic: "e", Cwd: t.TempDir(), Kind: "claude"})
	if err == nil || errors.Is(err, agentrunner.ErrMissingCapability) || !strings.Contains(err.Error(), "exited") {
		t.Fatalf("Start = %v; want a claude or holder exit, not a missing pid file", err)
	}
	if elapsed := time.Since(began); elapsed > p.StartTimeout/2 {
		t.Errorf("Start took %v; want it to fail before the start deadline", elapsed)
	}
}

func TestPty_StartWithoutPidFileFailsWithScreen(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	p.StartTimeout = 500 * time.Millisecond
	p.Env = append(p.Env, agentfake.TUINoPidFileEnv+"=1")
	_, err := p.Start(agentrunner.StartOptions{Label: "e-01", Epic: "e", Cwd: t.TempDir(), Kind: "claude"})
	if !errors.Is(err, agentrunner.ErrMissingCapability) || !strings.Contains(err.Error(), "Welcome to Claude Code") {
		t.Fatalf("Start = %v; want ErrMissingCapability with the screen", err)
	}
	if _, ok, _ := p.Find("e-01"); ok {
		t.Error("failed Start left a session behind")
	}
}

func TestPty_StuckPromptNudgesAndRetypesOnce(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	p.PromptGrace = 500 * time.Millisecond
	s, err := p.Start(agentrunner.StartOptions{Label: "e-01", Epic: "e", Cwd: t.TempDir(), Kind: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop(s)
	ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionStall})

	if err := p.Prompt(s, "do it"); !errors.Is(err, agentrunner.ErrNotDelivered) {
		t.Fatalf("Prompt = %v; want ErrNotDelivered", err)
	}
	in, err := os.ReadFile(agentfake.TUIInputPath(ptyHome(p), s.SessionID))
	if err != nil {
		t.Fatal(err)
	}
	if want := "do it\r" + "\r" + "\x15\x15\x15do it\r"; string(in) != want {
		t.Errorf("keys typed = %q; want submit, one nudge, one whole-input-cleared retype: %q", in, want)
	}
}

func TestPty_BlockedReasonIsWaitingFor(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	s, err := p.Start(agentrunner.StartOptions{Label: "e-01", Epic: "e", Cwd: t.TempDir(), Kind: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop(s)
	ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionBlock, WaitingFor: "approve Bash"})
	st, err := p.Wait(s, []agentrunner.State{agentrunner.StateBlocked}, 5*time.Second)
	if err != nil || st.BlockedReason != "approve Bash" {
		t.Fatalf("Wait = %+v, %v; want blocked on approve Bash", st, err)
	}
}

func TestPty_StartRecordsBothPidsAndLaunchArgs(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	cwd := t.TempDir()
	s, err := p.Start(agentrunner.StartOptions{Label: "e-01", Epic: "e", Cwd: cwd, Kind: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop(s)

	meta := readPtyMeta(t, p)
	sock := filepath.Join(p.Root, "e-01", holder.HolderSocketFile)
	if _, err := os.Stat(sock); err != nil {
		t.Fatalf("holder.sock while running: %v", err)
	}
	if meta.Runner != "pty" || meta.SessionID != s.SessionID || meta.Cwd != cwd {
		t.Errorf("meta = %+v; want runner pty, session %s, cwd %s", meta, s.SessionID, cwd)
	}
	for _, want := range []struct {
		name  string
		pid   int
		start string
	}{
		{"claude", meta.PID, meta.PIDStart},
		{"holder", meta.HolderPID, meta.HolderPIDStart},
	} {
		proc, ok, err := proctable.PS.Lookup(want.pid)
		if err != nil || !ok {
			t.Fatalf("%s pid %d not running: %v", want.name, want.pid, err)
		}
		if proc.Start != want.start {
			t.Errorf("%s start = %q, want %q", want.name, want.start, proc.Start)
		}
		if !strings.Contains(proc.Cmdline, s.SessionID) {
			t.Errorf("%s cmdline %q lacks the session id", want.name, proc.Cmdline)
		}
	}
	claude, _, _ := proctable.PS.Lookup(meta.PID)
	if got := strings.Count(claude.Cmdline, "--disallowedTools"); got != 1 {
		t.Errorf("claude cmdline %q has --disallowedTools %d times, want 1", claude.Cmdline, got)
	}
	if want := "--disallowedTools " + agentrunner.ClaudeDisallowedTools + "," + agentrunner.LoopDisallowedTools; !strings.Contains(claude.Cmdline, want) {
		t.Errorf("claude cmdline %q lacks %q", claude.Cmdline, want)
	}
	if got := strings.Count(claude.Cmdline, "--append-system-prompt"); got != 1 {
		t.Errorf("claude cmdline %q has --append-system-prompt %d times, want 1", claude.Cmdline, got)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"tui":"default"`, `"syncClaudeAiSkills":false`, `"statusLine"`, exe + "' claude statusline --agent-dir '" + filepath.Join(p.Root, "e-01") + "'"} {
		if !strings.Contains(claude.Cmdline, want) {
			t.Errorf("claude cmdline %q lacks %q", claude.Cmdline, want)
		}
	}
	if err := p.Prompt(s, "one\ntwo"); err != nil {
		t.Fatalf("Prompt = %v", err)
	}
	if got := fakeKeysTyped(t, p, s); got != "one\ntwo\r" {
		t.Errorf("keys typed = %q; want raw LF between lines and one Enter", got)
	}
	if err := p.Stop(s); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sock); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("holder.sock after Stop: %v; want gone", err)
	}
}

func readPtyMeta(t *testing.T, p *nativerunner.Pty) nativerunner.Meta {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(p.Root, "e-01", nativerunner.MetaFile))
	if err != nil {
		t.Fatal(err)
	}
	var meta nativerunner.Meta
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}
	return meta
}

func TestPty_ResumeStartsClaudeWithResumeAlone(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	const prev = "0b1f6c2e-5d1a-4a53-9a57-0c8f2f7f3a11"
	s, err := p.Start(agentrunner.StartOptions{Label: "e-01", Epic: "e", Cwd: t.TempDir(), Kind: "claude", ResumeSessionID: prev})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop(s)
	if s.SessionID != prev {
		t.Errorf("SessionID = %q, want the resumed %q", s.SessionID, prev)
	}
	meta := readPtyMeta(t, p)
	claude, _, _ := proctable.PS.Lookup(meta.PID)
	if !strings.Contains(claude.Cmdline, "--resume "+prev) || strings.Contains(claude.Cmdline, "--session-id") {
		t.Errorf("claude cmdline %q, want --resume %s and no --session-id", claude.Cmdline, prev)
	}
	if !strings.Contains(claude.Cmdline, "--append-system-prompt") {
		t.Errorf("claude cmdline %q lacks --append-system-prompt on resume", claude.Cmdline)
	}
}

func TestPty_ClaudeExitIsSessionDiedWithCode(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	s, err := p.Start(agentrunner.StartOptions{Label: "e-01", Epic: "e", Cwd: t.TempDir(), Kind: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop(s)
	ptyControl(t, p, s, agentfake.Control{Action: agentfake.ActionExit, Code: 3})
	_, err = p.Wait(s, []agentrunner.State{agentrunner.StateBlocked}, 5*time.Second)
	if !errors.Is(err, agentrunner.ErrSessionDied) || !strings.Contains(err.Error(), "claude exited (code 3)") {
		t.Fatalf("Wait = %v; want session died with code 3", err)
	}
}

// The holder's status reports the exit while it winds down, before exit-code is
// on disk.
func TestPty_ExitBeforeExitCodeFileIsClaudeExited(t *testing.T) {
	t.Parallel()
	p := &nativerunner.Pty{Root: t.TempDir()}
	err := nativerunner.Died(p, "e-01", fmt.Errorf("wait: %w", &holder.ClaudeExitedError{Code: 3}))
	if !errors.Is(err, agentrunner.ErrSessionDied) || !strings.HasSuffix(err.Error(), ": claude exited (code 3)") || strings.Contains(err.Error(), "holder failed") {
		t.Fatalf("died = %v; want session died: claude exited (code 3)", err)
	}
	err = nativerunner.Died(p, "e-01", fmt.Errorf("status: %w", holder.ErrHolderUnreachable))
	if !errors.Is(err, holder.ErrHolderUnreachable) || errors.Is(err, agentrunner.ErrSessionDied) {
		t.Fatalf("unreachable holder: died = %v; want ErrHolderUnreachable and not ErrSessionDied", err)
	}
}

func TestPty_HolderCrashIsSessionDied(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	s, err := p.Start(agentrunner.StartOptions{Label: "e-01", Epic: "e", Cwd: t.TempDir(), Kind: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop(s)
	meta := readPtyMeta(t, p)
	if err := syscall.Kill(meta.HolderPID, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	for _, verb := range []struct {
		name string
		call func() error
	}{
		{"Status", func() error { _, err := p.Status(s); return err }},
		{"Prompt", func() error { return p.Prompt(s, "hi") }},
	} {
		deadline := time.Now().Add(5 * time.Second)
		err := verb.call()
		for err == nil && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
			err = verb.call()
		}
		if !errors.Is(err, agentrunner.ErrSessionDied) || !strings.Contains(err.Error(), "holder") {
			t.Errorf("%s = %v; want session died naming the holder", verb.name, err)
		}
	}
}

func TestPty_CleanupRemovesStaleHolderSock(t *testing.T) {
	t.Parallel()
	p := &nativerunner.Pty{Root: t.TempDir()}
	dir := filepath.Join(p.Root, "e-01")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(dir, holder.HolderSocketFile)
	if err := os.WriteFile(sock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := agentrunner.Cleanup(p, "e-01"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(sock); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("holder.sock after Cleanup: %v; want gone", err)
	}
}

// An upgrade must never pause a live pty run: a holder that predates the
// version field and every optional op is still adopted.
func TestPty_ReattachAdoptsOlderHolder(t *testing.T) {
	t.Parallel()
	p, dir := preparePtyAgent(t, ptyAgentProcs())
	serveOldHolder(t, dir, map[string]any{
		"ping":   map[string]any{"pid": agentPID},
		"status": map[string]any{"claude": gxharness.PidStatus{Status: gxharness.ClaudeIdle}, "turn": 3},
	})

	s, verdict, err := p.Reattach("e-01")
	if err != nil || verdict != nativerunner.VerdictLive {
		t.Fatalf("Reattach = %v, %v; want live", verdict, err)
	}
	if got, ok, _ := p.Find("e-01"); !ok || got != s {
		t.Errorf("Find = %+v, %v; want %+v", got, ok, s)
	}
	st, err := p.Status(s)
	if err != nil || st.State != agentrunner.StateIdle || st.Turn != 3 || st.SessionID != agentSID {
		t.Errorf("Status = %+v, %v; want idle at turn 3 of %s", st, err, agentSID)
	}
}

// gatedProcs holds its first lookup until release closes.
type gatedProcs struct {
	*fakeProcs
	once    sync.Once
	entered chan struct{}
	release chan struct{}
}

func (g *gatedProcs) Lookup(pid int) (proctable.Process, bool, error) {
	g.once.Do(func() {
		close(g.entered)
		<-g.release
	})
	return g.fakeProcs.Lookup(pid)
}

// Reattach's ps lookup and holder dial can be slow, so they must not block
// calls for the runner's other sessions.
func TestPty_ReattachDoesNotBlockOtherCalls(t *testing.T) {
	t.Parallel()
	procs := &gatedProcs{fakeProcs: ptyAgentProcs(), entered: make(chan struct{}), release: make(chan struct{})}
	p, dir := preparePtyAgent(t, procs.fakeProcs)
	p.Procs = procs
	serveOldHolder(t, dir, map[string]any{"ping": map[string]any{"pid": agentPID}})

	done := make(chan error, 1)
	go func() {
		_, verdict, err := p.Reattach("e-01")
		if err == nil && verdict != nativerunner.VerdictLive {
			err = fmt.Errorf("verdict %v; want live", verdict)
		}
		done <- err
	}()
	<-procs.entered

	found := make(chan struct{})
	go func() {
		_, _, _ = p.Find("e-02")
		close(found)
	}()
	select {
	case <-found:
	case <-time.After(2 * time.Second):
		t.Error("Find blocked while Reattach was in progress")
	}
	close(procs.release)
	if err := <-done; err != nil {
		t.Fatalf("Reattach = %v", err)
	}
	if _, ok, _ := p.Find("e-01"); !ok {
		t.Error("Reattach did not adopt e-01")
	}
}

// Interactive claude stays alive after its turn, so any pty agent found dead
// died, even one whose last turn ended.
func TestPty_ReattachDeadAgentDied(t *testing.T) {
	t.Parallel()
	reused := proctable.Process{Start: "Tue Oct  7 09:00:00 2026", Cmdline: "claude --session-id " + agentSID}
	tests := []struct {
		name   string
		procs  func(*fakeProcs)
		silent bool
	}{
		{name: "holder gone", procs: func(f *fakeProcs) { f.kill(holderPID) }},
		{name: "claude gone", procs: func(f *fakeProcs) { f.kill(agentPID) }},
		{name: "holder pid reused", procs: func(f *fakeProcs) { f.procs[holderPID] = reused }},
		{name: "claude pid reused", procs: func(f *fakeProcs) { f.procs[agentPID] = reused }},
		{name: "holder lacks session id", procs: func(f *fakeProcs) {
			f.procs[holderPID] = proctable.Process{Start: holderStart, Cmdline: "vim notes.md"}
		}},
		{name: "socket silent", silent: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			procs := ptyAgentProcs()
			if tt.procs != nil {
				tt.procs(procs)
			}
			p, dir := preparePtyAgent(t, procs)
			if err := os.WriteFile(filepath.Join(dir, holder.ExitCodeFile), []byte("0\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if tt.silent {
				serveOldHolder(t, dir, nil)
			} else {
				serveOldHolder(t, dir, map[string]any{"ping": map[string]any{"pid": agentPID}})
			}

			_, verdict, err := p.Reattach("e-01")
			if err != nil || verdict != nativerunner.VerdictDied {
				t.Fatalf("Reattach = %v, %v; want died", verdict, err)
			}
			// A silent holder is findable, but as a dead session.
			if _, found, _ := p.Find("e-01"); found && !tt.silent {
				t.Error("a dead agent was adopted")
			}
		})
	}
}

// A restarted server's fresh runner finds the live holder a previous one left.
func TestPty_FindAdoptsUntrackedLiveHolder(t *testing.T) {
	t.Parallel()
	p, dir := preparePtyAgent(t, ptyAgentProcs())
	serveOldHolder(t, dir, map[string]any{
		"ping":   map[string]any{"pid": agentPID},
		"status": map[string]any{"claude": gxharness.PidStatus{Status: gxharness.ClaudeIdle}, "turn": 3},
	})

	s, ok, err := p.Find("e-01")
	if err != nil || !ok {
		t.Fatalf("Find = %v, %v; want found", ok, err)
	}
	again, ok, _ := p.Find("e-01")
	if !ok || again != s {
		t.Errorf("second Find = %+v, %v; want %+v", again, ok, s)
	}
	if st, err := p.Status(s); err != nil || st.State != agentrunner.StateIdle {
		t.Errorf("Status = %+v, %v; want idle", st, err)
	}
	if _, ok, err := p.Find("e-99"); ok || err != nil {
		t.Errorf("Find(e-99) = %v, %v; want not found", ok, err)
	}
}

func TestPty_FindDeadHolderIsNotFound(t *testing.T) {
	t.Parallel()
	procs := ptyAgentProcs()
	procs.kill(holderPID)
	p, _ := preparePtyAgent(t, procs)
	if _, ok, err := p.Find("e-01"); ok || err != nil {
		t.Errorf("Find = %v, %v; want not found", ok, err)
	}
}

// A holder killed while no call drives its session leaves nothing to mark it
// died, yet Find must stop reporting it (Retry refuses "live pane" otherwise).
func TestPty_FindForgetsAdoptedHolderThatWasKilled(t *testing.T) {
	t.Parallel()
	procs := ptyAgentProcs()
	p, dir := preparePtyAgent(t, procs)
	p.PollInterval = 10 * time.Millisecond
	serveOldHolder(t, dir, map[string]any{"ping": map[string]any{"pid": agentPID}})
	if _, ok, err := p.Find("e-01"); err != nil || !ok {
		t.Fatalf("Find = %v, %v; want found", ok, err)
	}

	procs.kill(holderPID)

	testutil.WaitFor(t, 10*time.Second, "Find to forget the killed holder", func() bool {
		_, ok, _ := p.Find("e-01")
		return !ok
	})
}

func TestPty_FindSilentHolderIsDead(t *testing.T) {
	t.Parallel()
	p, dir := preparePtyAgent(t, ptyAgentProcs())
	serveOldHolder(t, dir, nil)

	s, ok, err := p.Find("e-01")
	if err != nil || !ok {
		t.Fatalf("Find = %v, %v; want found", ok, err)
	}
	if _, err := p.Status(s); !errors.Is(err, agentrunner.ErrSessionDied) {
		t.Errorf("Status = %v; want session died", err)
	}
	if err := p.Prompt(s, "hi"); !errors.Is(err, agentrunner.ErrSessionDied) {
		t.Errorf("Prompt = %v; want session died", err)
	}
}

func TestPty_ListAdoptsUntrackedAgentsOfTheEpic(t *testing.T) {
	t.Parallel()
	p, dir := preparePtyAgent(t, ptyAgentProcs())
	serveOldHolder(t, dir, map[string]any{"ping": map[string]any{"pid": agentPID}})

	got, err := p.List("e")
	if err != nil || len(got) != 1 || got[0].Label != "e-01" {
		t.Fatalf("List(e) = %+v, %v; want [e-01]", got, err)
	}
	if got, err := p.List("other"); err != nil || len(got) != 0 {
		t.Errorf("List(other) = %+v, %v; want none", got, err)
	}
	if _, ok, _ := p.Find("e-01"); !ok {
		t.Error("List did not track e-01")
	}
}

func TestPty_ListSkipsDeadHolder(t *testing.T) {
	t.Parallel()
	procs := ptyAgentProcs()
	procs.kill(holderPID)
	p, _ := preparePtyAgent(t, procs)
	if got, err := p.List("e"); err != nil || len(got) != 0 {
		t.Errorf("List = %+v, %v; want none", got, err)
	}
}

const (
	holderPID   = agentPID + 1
	holderStart = "Mon Oct  6 09:59:59 2026"
)

// ptyAgentProcs is a process table where the holder and claude both still run.
func ptyAgentProcs() *fakeProcs {
	procs := agentProcs()
	procs.procs[holderPID] = proctable.Process{
		Start:   holderStart,
		Cmdline: "gx agent-holder --session-id " + agentSID + " -- claude --session-id " + agentSID,
	}
	return procs
}

// preparePtyAgent writes a pty agent directory as a previous server left it
// and returns a fresh runner over it.
func preparePtyAgent(t *testing.T, procs *fakeProcs) (*nativerunner.Pty, string) {
	t.Helper()
	p := &nativerunner.Pty{
		Root:            testutil.ShortDir(t),
		Procs:           procs,
		BackgroundTasks: func(agentrunner.Session, string) bool { return false },
	}
	dir := filepath.Join(p.Root, "e-01")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	meta, err := json.Marshal(nativerunner.Meta{
		Runner: "pty", Label: "e-01", Epic: "e", SessionID: agentSID,
		PID: agentPID, PIDStart: agentStart, HolderPID: holderPID, HolderPIDStart: holderStart,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, nativerunner.MetaFile), meta, 0o644); err != nil {
		t.Fatal(err)
	}
	return p, dir
}

// serveOldHolder answers dir's holder.sock ops from resps and every other op
// as unsupported, like a holder from an older gx. With nil resps it hangs up
// without answering, like a stuck holder.
func serveOldHolder(t *testing.T, dir string, resps map[string]any) {
	t.Helper()
	ln, err := net.Listen("unix", filepath.Join(dir, holder.HolderSocketFile))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			var req struct{ Op string }
			if json.NewDecoder(conn).Decode(&req) == nil && resps != nil {
				resp, ok := resps[req.Op]
				if !ok {
					resp = map[string]any{"error": "unsupported op " + req.Op}
				}
				_ = json.NewEncoder(conn).Encode(resp)
			}
			conn.Close()
		}
	}()
}

// While a deny-reason step runs, the holder refuses keys, and the runner
// reports that as ErrNotReady rather than a dead session.
func TestPty_KeysDuringDenyReasonAreNotReady(t *testing.T) {
	t.Parallel()
	p := newPty(t)
	p.Env = append(p.Env, holder.HolderDenyTimeoutEnv+"=1500ms")
	s := blockedPty(t, p, true)

	denied := make(chan error, 1)
	go func() {
		denied <- p.Answer(s, agentrunner.Answer{Decision: agentrunner.DecisionDeny, Text: "use rg"})
	}()
	testutil.WaitFor(t, 10*time.Second, "Interrupt refused as not ready", func() bool {
		return errors.Is(p.Interrupt(s), agentrunner.ErrNotReady)
	})
	if err := p.Answer(s, agentrunner.Answer{Decision: agentrunner.DecisionAllow}); !errors.Is(err, agentrunner.ErrNotReady) {
		t.Fatalf("Answer during the step = %v; want ErrNotReady", err)
	}
	<-denied
}
