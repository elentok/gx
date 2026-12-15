package prompt_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/transcript"
)

var launchPrompt = rigs.LaunchPrompt

type launchFixture struct {
	firstPromptFixture
	home string
	dir  string
}

// startLaunchSession starts a claude session whose "claude" is the TUI fake
// with env, and a slash first prompt.
func startLaunchSession(t *testing.T, env ...string) launchFixture {
	t.Helper()
	return startLaunchSessionWith(t, nil, env...)
}

func startLaunchSessionWith(t *testing.T, tune func(*server.Config), env ...string) launchFixture {
	t.Helper()
	f := rigs.StartLaunchSession(t, os.Getenv("PATH"), tune, env...)
	return launchFixture{firstPromptFixture{h: f.H, ctx: f.Ctx, evs: f.Evs, id: f.ID, conv: f.Conv}, f.Home, f.Dir}
}

// fixture is the servertest fixture the shared methods run on.
func (f launchFixture) fixture() rigs.LaunchFixture {
	return rigs.LaunchFixture{H: f.h, Ctx: f.ctx, Evs: f.evs, ID: f.id, Conv: f.conv, Home: f.home, Dir: f.dir}
}

func (f launchFixture) transcript() string {
	data, _ := os.ReadFile(transcript.PathIn(f.home, f.dir, f.conv))
	return string(data)
}

func (f launchFixture) launchRecords() int { return f.fixture().LaunchRecords() }

func (f launchFixture) waitForUserRecord(t *testing.T) {
	t.Helper()
	f.fixture().WaitForUserRecord(t)
}

func (f launchFixture) assertNoActionable(t *testing.T) {
	t.Helper()
	snap, err := f.h.Client.Snapshot(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range snap.Sessions {
		if s.ID == f.id && s.Actionable.GxRaised {
			t.Errorf("actionable = %+v, want none", s.Actionable)
		}
	}
}

// Large: an unknown slash prompt could fail silently, which needs the live server and a pane.
func TestFirstPromptLaunch_AlwaysUnknownSlashPromptEndsInAVisibleFailure(t *testing.T) {
	t.Parallel()
	f := startLaunchSession(t, agentfake.TUIUnknownSkillEnv+"=1")
	got := f.gxActionable(t)
	if got.Kind != wire.DeliveryUnknownCommand || !strings.Contains(got.Reason, "Unknown command:") || len(got.Action) != 1 || got.Action[0] != launchPrompt {
		t.Errorf("actionable = %+v, want the prompt as a one-step Action and an Unknown command reason", got)
	}
}

// Large: resends could give up before a late command registry fills, which needs the live server and a pane.
func TestFirstPromptLaunch_LateRegistryIsDeliveredAfterResends(t *testing.T) {
	t.Parallel()
	// The registry fills after the unknown grace would have ended in the
	// always-unknown test, so only a longer grace lets the resends win.
	f := startLaunchSessionWith(t, func(c *server.Config) { c.LaunchTimings.Window = 5 * time.Second },
		agentfake.TUIRegistryDelayEnv+"=1500ms")
	f.waitForUserRecord(t)
	if n := strings.Count(f.transcript(), agentfake.UnknownCommandText("/gx-implement")); n < 2 {
		t.Errorf("unknown-command records = %d, want the prompt resent at least once", n)
	}
	f.assertNoActionable(t)
}

// Large: an accepted slash prompt could be resent and run twice, which needs the live server and a pane.
func TestFirstPromptLaunch_AcceptedSlashPromptIsSentOnce(t *testing.T) {
	t.Parallel()
	f := startLaunchSession(t)
	f.waitForUserRecord(t)
	time.Sleep(time.Second) // negative wait: a resend would come within a few ResendEvery
	if n := f.launchRecords(); n != 1 {
		t.Errorf("launch records = %d, want exactly 1", n)
	}
	f.assertNoActionable(t)
}

const vimEvent = "shown after an editorMode normal launch"

func (f launchFixture) vimEvents() int {
	data, _ := os.ReadFile(server.LogPath(f.h.StateDir))
	return strings.Count(string(data), vimEvent)
}

// typedIn counts the launch command records in conversation conv's transcript.
func (f launchFixture) typedIn(conv string) int {
	msgs, _, _ := transcript.ReadChat(transcript.PathIn(f.home, f.dir, conv), "")
	n := 0
	for _, m := range msgs {
		if m.Text == launchPrompt {
			n++
		}
	}
	return n
}

func (f launchFixture) currentConv(t *testing.T) string {
	t.Helper()
	conv, _ := readMeta(t, f.h, f.id)["conversation_id"].(string)
	return conv
}

func wedge(t *testing.T, mode string, launches int) string {
	return agentfake.TUIVimWedgeEnv + "=" + mode + ":" + strconv.Itoa(launches) + ":" + filepath.Join(t.TempDir(), "launches")
}

// Large: a vim wedge at launch could lose the first prompt or restart twice, which needs a real restart of the pane.
func TestFirstPromptVim(t *testing.T) {
	t.Parallel()
	t.Run("FooterOnceRestartsOnceAndTypesInTheNewConversation", func(t *testing.T) {
		t.Parallel()
		for _, mode := range []string{"INSERT", "NORMAL"} {
			t.Run(mode, func(t *testing.T) {
				t.Parallel()
				f := startLaunchSession(t, wedge(t, mode, 1))
				first := f.conv
				servertest.WaitFor(t, 30*time.Second, "the prompt typed in the new conversation", func() bool {
					conv := f.currentConv(t)
					return conv != first && f.typedIn(conv) > 0
				})
				if n := f.typedIn(first); n != 0 {
					t.Errorf("prompt typed in the first conversation %d times, want 0", n)
				}
				meta := readMeta(t, f.h, f.id)
				if meta["id"] != f.id || meta["run"].(float64) < 2 {
					t.Errorf("meta = %v, want the same id and a new run", meta)
				}
				if n := f.vimEvents(); n != 1 {
					t.Errorf("vim events = %d, want 1", n)
				}
				f.assertNoActionable(t)
			})
		}
	})

	t.Run("FooterOnBothLaunchesLogsTwiceAndEndsInTheExistingActionable", func(t *testing.T) {
		t.Parallel()
		f := startLaunchSession(t, wedge(t, "INSERT", 2))
		got := f.gxActionable(t)
		if !strings.Contains(got.Reason, "prompt not delivered") || len(got.Action) != 1 || got.Action[0] != launchPrompt {
			t.Errorf("actionable = %+v, want the prompt-not-delivered Actionable with the prompt as its Action", got)
		}
		if n := f.vimEvents(); n != 2 {
			t.Errorf("vim events = %d, want 2", n)
		}
		if run := readMeta(t, f.h, f.id)["run"].(float64); run != 2 {
			t.Errorf("run = %v, want exactly one restart", run)
		}
	})

	t.Run("NoFooterMeansNoRestartAndNoEvent", func(t *testing.T) {
		t.Parallel()
		f := startLaunchSession(t)
		f.waitForUserRecord(t)
		if n := f.vimEvents(); n != 0 {
			t.Errorf("vim events = %d, want 0", n)
		}
		if conv := f.currentConv(t); conv != f.conv {
			t.Errorf("conversation = %s, want the first (%s)", conv, f.conv)
		}
	})

	t.Run("CodexSessionShowsNoCheck", func(t *testing.T) {
		t.Parallel()
		h, _, _, id, _ := startFakeSessionWith(t, wire.CreateSessionRequest{Harness: "codex", Prompt: "fix the bug"},
			servertest.WithEnv("PATH="+servertest.FakeCodexDir(t)+string(os.PathListSeparator)+os.Getenv("PATH")))
		runBefore := readMeta(t, h, id)["run"]
		logPath := server.LogPath(h.StateDir)
		servertest.WaitFor(t, 30*time.Second, "the first prompt typed", func() bool {
			data, _ := os.ReadFile(logPath)
			return strings.Contains(string(data), "first prompt typed")
		})
		data, _ := os.ReadFile(logPath)
		if strings.Contains(string(data), vimEvent) {
			t.Error("vim event logged for a Codex session")
		}
		if got := readMeta(t, h, id)["run"]; got != runBefore {
			t.Errorf("run = %v, want %v: a Codex session is never restarted", got, runBefore)
		}
	})
}
