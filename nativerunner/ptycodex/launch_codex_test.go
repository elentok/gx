package ptycodex

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/agentrunner/codexui"
	"github.com/elentok/gx/agentrunner/deliver"
	"github.com/elentok/gx/codexsession"
	gxharness "github.com/elentok/gx/harness"
	"github.com/elentok/gx/testutil/agentfake/codex"
)

const testNoteFile = "/store/e/launch/01-note.md"

// launchedInstructions starts a Codex session with opts and returns the
// developer_instructions value of its recorded launch argv ("" when absent).
func launchedInstructions(t *testing.T, noteFile string) string {
	t.Helper()
	p, home := codexRunner(t)
	s, err := p.Start(agentrunner.StartOptions{
		Label: "e-01", Epic: "e", Cwd: realDir(t), Kind: gxharness.Codex,
		Args:     gxharness.CodexArgs(gxharness.CodexArgsInput{}),
		NoteFile: noteFile,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Stop(s) })
	st, err := p.Wait(s, []agentrunner.State{agentrunner.StateIdle}, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	launches, err := codex.ReadCodexLaunches(home, st.SessionID)
	if err != nil || len(launches) != 1 {
		t.Fatalf("launches = %v, %v; want one", launches, err)
	}
	for i, a := range launches[0] {
		if i > 0 && launches[0][i-1] == "-c" && strings.HasPrefix(a, "developer_instructions=") {
			return strings.TrimPrefix(a, "developer_instructions=")
		}
	}
	return ""
}

func TestPtyCodex_NoteFileSentenceFollowsTheLoopPrompt(t *testing.T) {
	t.Parallel()
	got := launchedInstructions(t, testNoteFile)
	want := strconv.Quote(gxharness.GXSystemPromptFor(gxharness.Codex) + " " + gxharness.GXNoteSentence(testNoteFile))
	if got != want {
		t.Errorf("developer_instructions = %s; want %s", got, want)
	}
	if strings.Contains(got, "\n") {
		t.Errorf("developer_instructions has a newline: %q", got)
	}
}

func TestPtyCodex_NoNoteKeepsTheLoopPromptAlone(t *testing.T) {
	t.Parallel()
	got := launchedInstructions(t, "")
	if want := strconv.Quote(gxharness.GXSystemPromptFor(gxharness.Codex)); got != want {
		t.Errorf("developer_instructions = %s; want %s", got, want)
	}
}

func TestPtyCodex_LaunchPromptIsDeliveredByTheRolloutsUserRecord(t *testing.T) {
	t.Parallel()
	const prompt = "$gx-implement x/1"
	for _, changePath := range []bool{false, true} {
		name := "reused label"
		if changePath {
			name = "rollout path changes after send"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			const label, oldID, newID = "e-01", "thread-old", "thread-new"
			p, home := codexRunner(t, codex.CodexIDEnv+"="+newID)
			p.LaunchTimings = deliver.LaunchTimings{Grace: 2 * time.Second, RetypeEvery: time.Hour}
			cwd := realDir(t)
			seedCodexLaunchRollout(t, home, cwd, oldID, prompt)
			dir := filepath.Join(p.Root, label)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			recordSession := func(id string) {
				t.Helper()
				path := filepath.Join(dir, gxharness.CodexSessionFile)
				if err := os.WriteFile(path+".tmp", fmt.Appendf(nil, `{"session_id":%q}`, id), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(path+".tmp", path); err != nil {
					t.Fatal(err)
				}
			}
			recordSession(oldID)
			// OwnArgs leaves the hook under the test's control.
			s, err := p.Start(agentrunner.StartOptions{Label: label, Epic: "e", Cwd: cwd, Kind: gxharness.Codex, OwnArgs: true})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = p.Stop(s) })
			if got := gxharness.ReadCodexSessionID(dir); got != "" {
				t.Errorf("session marker after Start = %q; want no leftover marker", got)
			}
			ctx := context.Background()
			if changePath {
				recordSession(oldID)
				ctx = agentrunner.WithLaunchMark(ctx, func(mark string) {
					if mark == agentrunner.MarkTyped {
						recordSession(newID)
					}
				})
			}

			if err := p.PromptLaunch(ctx, s, prompt, nil); err != nil {
				t.Fatalf("PromptLaunch = %v; want nil once the new rollout holds the prompt", err)
			}
			path, ok, err := codexsession.RolloutPathIn(home, newID)
			if err != nil || !ok {
				t.Fatalf("new rollout path = %q, %t, %v; want a path", path, ok, err)
			}
			got, ok, err := codexsession.FirstPrompt(path, 0)
			if err != nil || !ok || got.Text != prompt {
				t.Fatalf("first prompt in %s = %q, %t, %v; want %q", path, got.Text, ok, err, prompt)
			}
		})
	}
}

func seedCodexLaunchRollout(t *testing.T, home, cwd, id, prompt string) {
	t.Helper()
	dir := filepath.Join(home, "sessions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	meta := fmt.Sprintf(`{"type":"session_meta","timestamp":"2000-01-01T00:00:00Z","payload":{"cwd":%q,"source":"cli"}}`, cwd)
	user := fmt.Sprintf(`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":%q}]}}`, prompt)
	// The old offset is past the end of the new rollout's first prompt.
	data := meta + "\n" + user + strings.Repeat(" ", 32<<10) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "rollout-"+id+".jsonl"), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Large: an old matching prompt on resume could count as delivered, which needs a real pty and rollout.
func TestPtyCodex_ResumedLaunchOnlyProvesNewUserRecords(t *testing.T) {
	t.Parallel()
	const id, prompt = "thread-resume", "$gx-implement x/1"
	for _, tc := range []struct {
		name, previousPrompt, drop string
		want                       error
	}{
		{"append to same rollout", "the previous prompt", "0", nil},
		{"ignore matching old prompt", prompt, "1", agentrunner.ErrNotDelivered},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p, home := codexRunner(t, codex.CodexDropPromptEnv+"="+tc.drop)
			p.LaunchTimings = deliver.LaunchTimings{Grace: 1500 * time.Millisecond, RetypeEvery: time.Hour}
			cwd := realDir(t)
			seedCodexLaunchRollout(t, home, cwd, id, tc.previousPrompt)
			// Start without a SessionStart hook. The resume id identifies the
			// existing rollout before the next prompt is sent.
			s, err := p.Start(agentrunner.StartOptions{
				Label: "e-01", Epic: "e", Cwd: cwd, Kind: gxharness.Codex, OwnArgs: true, ResumeSessionID: id,
			})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = p.Stop(s) })

			if err := p.PromptLaunch(context.Background(), s, prompt, nil); !errors.Is(err, tc.want) {
				t.Fatalf("PromptLaunch = %v; want %v", err, tc.want)
			}
		})
	}
}

func TestPtyCodex_UnknownUntilInstalledLaunchIsRetypedThenStarts(t *testing.T) {
	t.Parallel()
	p, codexHome := codexRunner(t, codex.CodexUnknownUntilInstalledEnv+"=1")
	p.LaunchTimings = deliver.LaunchTimings{Grace: 10 * time.Second, Window: time.Minute, RetypeEvery: 100 * time.Millisecond, Poll: 20 * time.Millisecond}
	s := startCodex(t, p, realDir(t))
	var decisions []string

	err := p.PromptLaunch(context.Background(), s, "$gx-implement x/1", func(d string) {
		if len(decisions) == 0 {
			skillDir := filepath.Join(filepath.Dir(codexHome), ".agents", "skills", "gx-implement")
			if err := os.MkdirAll(skillDir, 0o755); err != nil {
				t.Error(err)
			}
			if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("# skill\n"), 0o644); err != nil {
				t.Error(err)
			}
		}
		decisions = append(decisions, d)
	})

	if err != nil {
		t.Fatalf("PromptLaunch = %v; want nil once the skill is installed", err)
	}
	if len(decisions) == 0 || slices.ContainsFunc(decisions, func(d string) bool { return d != string(claudeui.NudgePrompt) }) {
		t.Errorf("decisions = %v; want only %q, at least one", decisions, claudeui.NudgePrompt)
	}
}

func TestPtyCodex_NeverAcceptedLaunchIsRetypedThenErrUnknownSkill(t *testing.T) {
	t.Parallel()
	p, _ := codexRunner(t, codex.CodexUnknownSkillEnv+"=1")
	p.LaunchTimings = deliver.LaunchTimings{Grace: time.Minute, Window: 400 * time.Millisecond, RetypeEvery: 100 * time.Millisecond, Poll: 20 * time.Millisecond}
	s := startCodex(t, p, realDir(t))
	var decisions []string

	err := p.PromptLaunch(context.Background(), s, "$gx-implement x/1", func(d string) { decisions = append(decisions, d) })

	if !errors.Is(err, agentrunner.ErrUnknownSkill) {
		t.Fatalf("PromptLaunch = %v; want ErrUnknownSkill once the window ends", err)
	}
	if len(decisions) == 0 || slices.ContainsFunc(decisions, func(d string) bool { return d != string(claudeui.NudgePrompt) }) {
		t.Errorf("decisions = %v; want only %q, at least one", decisions, claudeui.NudgePrompt)
	}
}

func TestPtyCodex_UnknownSkillLaunchFailsFastWithErrUnknownSkill(t *testing.T) {
	t.Parallel()
	p, _ := codexRunner(t, codex.CodexUnknownSkillEnv+"=1")
	p.LaunchTimings = deliver.LaunchTimings{Grace: time.Minute, Window: 200 * time.Millisecond, RetypeEvery: time.Hour}
	s := startCodex(t, p, realDir(t))

	start := time.Now()
	err := p.PromptLaunch(context.Background(), s, "$gx-implement x/1", nil)

	if !errors.Is(err, agentrunner.ErrUnknownSkill) || !strings.Contains(err.Error(), codexui.UnknownCommandMarker) {
		t.Fatalf("PromptLaunch = %v; want ErrUnknownSkill naming %q", err, codexui.UnknownCommandMarker)
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Errorf("PromptLaunch took %v; want seconds", elapsed)
	}
}

func TestPtyCodex_UnknownUntilInstalledSkillLaunchesOnceInstalled(t *testing.T) {
	t.Parallel()
	p, codexHome := codexRunner(t, codex.CodexUnknownUntilInstalledEnv+"=1")
	p.LaunchTimings = deliver.LaunchTimings{Grace: time.Minute, Window: 200 * time.Millisecond, RetypeEvery: time.Hour}
	s := startCodex(t, p, realDir(t))

	if err := p.PromptLaunch(context.Background(), s, "$gx-implement x/1", nil); !errors.Is(err, agentrunner.ErrUnknownSkill) {
		t.Fatalf("first PromptLaunch = %v; want ErrUnknownSkill", err)
	}
	skillDir := filepath.Join(filepath.Dir(codexHome), ".agents", "skills", "gx-implement")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("# skill\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p.LaunchTimings = deliver.LaunchTimings{Grace: 10 * time.Second, Window: 5 * time.Second, RetypeEvery: time.Hour}

	if err := p.PromptLaunch(context.Background(), s, "$gx-implement x/1", nil); err != nil {
		t.Fatalf("PromptLaunch after the install = %v; want nil", err)
	}
}

// Large: a prompt could be retyped with no marker on the pane, which needs a real pty.
func TestPtyCodex_DroppedLaunchPromptIsTypedOnceThenNotDelivered(t *testing.T) {
	t.Parallel()
	p, _ := codexRunner(t, codex.CodexDropPromptEnv+"=1")
	p.LaunchTimings = deliver.LaunchTimings{Grace: 1500 * time.Millisecond, RetypeEvery: 300 * time.Millisecond}
	s := startCodex(t, p, realDir(t))
	var mu sync.Mutex
	var decisions []string

	err := p.PromptLaunch(context.Background(), s, "$gx-implement x/1", func(d string) {
		mu.Lock()
		decisions = append(decisions, d)
		mu.Unlock()
	})

	if !errors.Is(err, agentrunner.ErrNotDelivered) || !strings.Contains(err.Error(), "no user record after") {
		t.Fatalf("PromptLaunch = %v; want ErrNotDelivered saying no user record after the grace", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(decisions) != 0 {
		t.Errorf("decisions = %v; want no retype for a prompt with no marker on the pane", decisions)
	}
}
