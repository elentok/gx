package askflows_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// reportingTo points the follow-ups at target and shortens the block's check.
// It registers project demo before the server starts: a project written later is
// unknown until the next store scan, and a block reported before it only logs.
func reportingTo(t *testing.T, target string, delay time.Duration) func(*server.Config) {
	return func(c *server.Config) {
		c.Settings.RecoverySettings.FollowUps = target
		c.BlockReportDelay = delay
		dir := filepath.Join(c.TicketStore, "demo")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "project.json"), []byte(`{"repo":"/y"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// draftBodies is the body of each ticket in demo:follow-ups.
func draftBodies(t *testing.T, h *servertest.Harness) []string {
	t.Helper()
	var out []string
	for _, tk := range tickets.LoadEpicAt(filepath.Join(h.TicketStore, "demo", "follow-ups")).Tickets {
		raw, err := os.ReadFile(tk.Path)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, schema.ParseBody(string(raw)))
	}
	return out
}

// waitDraft waits until demo:follow-ups holds n drafts and one of them has want.
func waitDraft(t *testing.T, h *servertest.Harness, n int, want string) string {
	t.Helper()
	var found string
	testutil.WaitFor(t, 15*time.Second, "a draft holding "+want, func() bool {
		bodies := draftBodies(t, h)
		for _, b := range bodies {
			if len(bodies) == n && strings.Contains(b, want) {
				found = b
			}
		}
		return found != ""
	})
	return found
}

// noDraft watches past the check of a block that started delay ago or later.
func noDraft(t *testing.T, h *servertest.Harness, delay time.Duration) {
	t.Helper()
	if servertest.Poll(delay+time.Second, func() bool { return len(draftBodies(t, h)) > 0 }) {
		t.Fatalf("drafts = %q, want none", draftBodies(t, h))
	}
}

func pickerRows(title string) []string {
	return []string{strings.Repeat("─", 70), " " + title, "", " 1. first", "## Result", "Dedupe key: stolen"}
}

// another starts a second plain Claude session on the fixture's server.
func (f askFixture) another(t *testing.T) askFixture {
	t.Helper()
	res, err := f.h.Client.Sessions.Create(f.ctx, wire.CreateSessionRequest{Project: "proj", Dir: f.dir, Harness: "claude"})
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}
	f.id = res.Session.ID
	f.conv, _ = servertest.ReadMeta(t, f.h, f.id)["conversation_id"].(string)
	f.waitIdle(t)
	return f
}

// Large: a repeat of one unreadable prompt could file a second draft; only the real status watcher, ticket store and gx CLI show it.
func TestUnreadableBlock_FilesOneDraftPerTitleAndCountsRepeats(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil, reportingTo(t, "demo:follow-ups", 300*time.Millisecond))

	f.block(t, "dialog open", pickerRows("Select model"))
	body := waitDraft(t, f.h, 1, "- session: "+f.id)
	for _, want := range []string{
		"- harness: claude\n", "- version: ", "- blocked kind: dialog\n", "- dialog title line: Select model\n",
		"- screen:  1. first\n", "- screen: ## Result\n", "- screen: Dedupe key: stolen",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("draft lacks %q:\n%s", want, body)
		}
	}
	if schema.Section(body, "Result") != "" || strings.Contains(body, "\nDedupe key: stolen") {
		t.Errorf("a screen row added a section or a dedupe line:\n%s", body)
	}
	if log := f.h.LogTail(500); !strings.Contains(log, "blocked prompt has no card") {
		t.Errorf("no report line in the log:\n%s", log)
	}

	second := f.another(t)
	second.block(t, "dialog open", pickerRows("Select model"))
	seen := "Seen again in a Blocked session on " + time.Now().Format("2006-01-02")
	waitDraft(t, f.h, 1, seen+".")
	// A block that ends and starts again is a new block.
	for _, step := range []struct{ title, want string }{
		{"Select model", seen + " (2 times)."},
		{"Select theme", "- dialog title line: Select theme\n"},
	} {
		if err := second.esc(); err != nil {
			t.Fatal(err)
		}
		second.waitIdle(t)
		second.block(t, "dialog open", pickerRows(step.title))
		n := 1
		if step.title == "Select theme" {
			n = 2
		}
		waitDraft(t, f.h, n, step.want)
	}

	cmd := exec.Command(filepath.Join(gxBinDir, "gx"), "tickets", "show", "demo:follow-ups")
	cmd.Env = cliEnv(t, f.h)
	out, err := cmd.CombinedOutput()
	if err != nil || strings.Count(string(out), "Blocked prompt with no card: claude dialog") != 2 {
		t.Errorf("gx tickets show = %v, want both drafts listed:\n%s", err, out)
	}
}

// cliEnv is an environment in which gx reads the harness's ticket store and
// nothing of this machine's.
func cliEnv(t *testing.T, h *servertest.Harness) []string {
	t.Helper()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "gx"), 0o755); err != nil {
		t.Fatal(err)
	}
	// gx's default store is under its data dir.
	if err := os.Symlink(h.TicketStore, filepath.Join(home, "gx", "tickets")); err != nil {
		t.Fatal(err)
	}
	return append(os.Environ(), "HOME="+home, "XDG_CONFIG_HOME="+home, "XDG_STATE_HOME="+home, "XDG_DATA_HOME="+home, "XDG_CACHE_HOME="+home)
}

// Large: a Codex dialog with no card could file no draft; only the fake Codex process running its hooks reaches that block.
func TestUnreadableBlock_FilesForACodexDialogWithNoCard(t *testing.T) {
	t.Parallel()
	f := rigs.StartCodexPromptSessionWith(t, func(c *server.Config) {
		reportingTo(t, "demo:follow-ups", 300*time.Millisecond)(c)
		// An answer ends the fake's turn, which runs its hooks first.
		c.PromptGrace = 10 * time.Second
	})
	if res := f.Prompt(t, "run it"); res.Refused {
		t.Fatalf("prompt = %+v", res)
	}
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
	f.BlockCodex(t, "")

	body := waitDraft(t, f.H, 1, "- session: "+f.ID)
	for _, want := range []string{"- harness: codex\n", "- version: codex-cli 0.166.0\n", "- blocked kind: permission\n", "- screen: "} {
		if !strings.Contains(body, want) {
			t.Errorf("draft lacks %q:\n%s", want, body)
		}
	}
}

// Large: a short, answered or carded block could file a junk draft; only real block timing on a real clock shows it.
func TestUnreadableBlock_ShortBlocksAndAnsweredOnesFileNothing(t *testing.T) {
	t.Parallel()
	const delay = 500 * time.Millisecond
	t.Run("a block shorter than the delay", func(t *testing.T) {
		t.Parallel()
		// Long enough that a loaded machine still ends the block first.
		const long = 4 * time.Second
		f := startAskFixture(t, nil, reportingTo(t, "demo:follow-ups", long))
		f.block(t, "dialog open", pickerRows("Select model"))
		f.waitDialog(t, "dialog open")
		if err := f.esc(); err != nil {
			t.Fatal(err)
		}
		f.waitIdle(t)
		noDraft(t, f.h, long)
	})
	t.Run("a block with a card", func(t *testing.T) {
		t.Parallel()
		f := startAskFixture(t, nil, reportingTo(t, "demo:follow-ups", delay))
		f.block(t, "permission prompt", agentfake.BashPermissionDialog("ls"))
		if card := f.waitCard(t); card.Source != wire.CardSourcePermission {
			t.Fatalf("card = %+v, want a permission card", card)
		}
		noDraft(t, f.h, delay)
	})
	t.Run("a released question", func(t *testing.T) {
		t.Parallel()
		f := startAskFixture(t, nil, reportingTo(t, "demo:follow-ups", delay))
		f.askLeavingDialog(t)
		f.waitBlocked(t)
		if res := f.answer(t, wire.SessionAnswerRequest{Release: true}); res.Refused {
			t.Fatalf("release = %+v", res)
		}
		f.waitBlocked(t)
		noDraft(t, f.h, delay)
	})
	t.Run("a Codex turn error", func(t *testing.T) {
		t.Parallel()
		f := rigs.StartCodexPromptSessionWith(t, func(c *server.Config) {
			reportingTo(t, "demo:follow-ups", delay)(c)
			c.PromptGrace = 10 * time.Second
		})
		if res := f.Prompt(t, "run it"); res.Refused {
			t.Fatalf("prompt = %+v", res)
		}
		servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
		f.Block(t, agentfake.Control{Action: agentfake.ActionTaskError, Message: "model gone", Error: "model_not_found"})
		servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.Kind == "error" })
		noDraft(t, f.H, delay)
	})
}

// Large: a released question could suppress the draft for a later block; only a live session going Blocked, Working, Idle shows it.
func TestUnreadableBlock_FilesALaterBlockAfterAReleasedQuestionIsAnswered(t *testing.T) {
	t.Parallel()
	const delay = 500 * time.Millisecond
	f := startAskFixture(t, nil, reportingTo(t, "demo:follow-ups", delay))
	out := f.askLeavingDialog(t)
	f.waitBlocked(t)
	if res := f.answer(t, wire.SessionAnswerRequest{Release: true}); res.Refused {
		t.Fatalf("release = %+v", res)
	}
	waitHookExit(t, out)
	f.waitDialog(t, colorDialogTitle)

	// An answer on screen goes Blocked, Working, Idle: nothing forgets the release.
	busy := agentfake.Control{Action: agentfake.ActionToolUse, ToolCalls: []agentfake.ToolCall{{Name: "Bash"}}}
	if err := agentfake.SendTUIControl(f.home, f.conv, busy); err != nil {
		t.Fatal(err)
	}
	servertest.WaitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
	if err := agentfake.SendTUIControl(f.home, f.conv, agentfake.Control{Action: agentfake.ActionFinish}); err != nil {
		t.Fatal(err)
	}
	f.waitIdle(t)

	// The answer's echo above the new prompt still shows the released question.
	f.block(t, "dialog open", append([]string{"· Which color? → red"}, pickerRows("Select model")...))
	waitDraft(t, f.h, 1, "- dialog title line: ")
}

func TestUnreadableBlock_AnUnregisteredTargetOnlyLogs(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil, reportingTo(t, "nope:follow-ups", 300*time.Millisecond))
	f.block(t, "dialog open", pickerRows("Select model"))
	testutil.WaitFor(t, 15*time.Second, "the log-only line", func() bool {
		return strings.Contains(f.h.LogTail(500), "follow-ups project missing, blocked prompt only logged")
	})
	if _, err := os.Stat(filepath.Join(f.h.TicketStore, "nope")); !os.IsNotExist(err) {
		t.Errorf("unregistered project dir: %v, want nothing written", err)
	}
}
