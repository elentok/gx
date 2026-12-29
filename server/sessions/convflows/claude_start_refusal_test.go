package convflows_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/migratefail"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	loginwire "github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/server/wire/ops"
	startwire "github.com/elentok/gx/server/wire/startdesign"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/claudefake"
	"github.com/elentok/gx/tickets"
)

func TestClaudeStartRefusal(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		block   func(*claudefake.State)
		state   claudeauth.State
		reason  string
		message string
	}{
		{"logged out", logOutClaude, claudeauth.StateLoggedOut, loginwire.ReasonClaudeLoggedOut, "Claude is logged out"},
		{"keychain locked", lockKeychain, claudeauth.StateLocked, loginwire.ReasonClaudeKeychainLocked, "The keychain on the gx Mac is locked"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			servertest.WriteTicketWith(t, store, "proj", "loop", "01", "broken", servertest.TicketOpts{PauseReason: "merge-conflict"})
			servertest.WriteTicket(t, store, "proj", "later-backlog", "01", "idea", "")
			if err := os.WriteFile(filepath.Join(store, "proj", "later-backlog", "ticket.md"), []byte("---\nkind: backlog\n---\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			fake := claudefake.New(t)
			f := rigs.StartDesignsIn(t, store, servertest.WithClaudeLogin(fake), servertest.WithDefaultHarness("claude"))
			waitClaudeLogin(t, f.H, claudeauth.StateLoggedIn)
			fake.Update(c.block)
			waitClaudeLogin(t, f.H, c.state)
			if err := migratefail.Record(f.H.StateDir, "proj", "boom"); err != nil {
				t.Fatal(err)
			}
			check := func(entry string, res wire.SessionResult, err error) {
				t.Helper()
				if err != nil {
					t.Fatalf("%s: %v", entry, err)
				}
				if !res.Refused || res.Reason != c.reason || res.Message != c.message {
					t.Errorf("%s = %+v, want refusal %s %q", entry, res, c.reason, c.message)
				}
			}

			res, err := f.H.Client.Sessions.Create(f.Ctx, wire.CreateSessionRequest{Project: "proj", Dir: f.Repo, Harness: "claude"})
			check("create", res, err)

			code, body := servertest.WebPostJSON(t, f.Base+"/v1/sessions/create",
				`{"project":"proj","worktree":"wt","harness":"claude"}`, f.Ck, "", servertest.JSONPost(f.Base))
			var web wire.SessionResult
			if err := json.Unmarshal([]byte(body), &web); err != nil {
				t.Fatalf("web create: status %d, body %q: %v", code, body, err)
			}
			check("web create", web, nil)

			res, err = f.H.Client.Sessions.StartDesign(f.Ctx, startwire.StartDesignRequest{Project: "proj", Backlog: "later-backlog"})
			check("start design", res, err)

			fix, err := f.H.Client.Sessions.FixAgent(f.Ctx, wire.FixAgentRequest{Address: "proj:loop/01"})
			check("fix ticket", fix.SessionResult, err)
			fix, err = f.H.Client.Sessions.FixAgent(f.Ctx, wire.FixAgentRequest{Project: "proj"})
			check("fix migration", fix.SessionResult, err)

			entries, err := os.ReadDir(f.H.SessionsDir)
			if err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				t.Errorf("session dirs written: %v", entries)
			}
			if out, err := exec.Command("git", "-C", f.Repo, "branch", "--list", "wt").Output(); err != nil || len(out) != 0 {
				t.Errorf("worktree branch written: %q, %v", out, err)
			}

			// Codex starts are not refused.
			res, err = f.H.Client.Sessions.Create(f.Ctx, wire.CreateSessionRequest{Project: "proj", Dir: f.Repo, Harness: "codex"})
			if err != nil {
				t.Fatal(err)
			}
			if res.Refused {
				t.Errorf("codex create = %+v, want a session", res)
			}
		})
	}
}

func TestClaudeStartRefusal_CleanupAgent(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		harness string
		block   func(*claudefake.State)
		state   claudeauth.State
		reason  string
		message string
	}{
		{"logged out", "claude", logOutClaude, claudeauth.StateLoggedOut, loginwire.ReasonClaudeLoggedOut, "Claude is logged out"},
		{"keychain locked", "claude", lockKeychain, claudeauth.StateLocked, loginwire.ReasonClaudeKeychainLocked, "The keychain on the gx Mac is locked"},
		{"codex project", "codex", logOutClaude, claudeauth.StateLoggedOut, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			servertest.WriteTicket(t, store, "proj", "open-epic", "01", "first", "")
			fake := claudefake.New(t)
			fake.Update(c.block)
			f := rigs.StartDesignsIn(t, store, servertest.WithClaudeLogin(fake), servertest.WithDefaultHarness(c.harness))
			addIdleBranch(t, f.Repo, "unresolved")
			waitClaudeLogin(t, f.H, c.state)
			// Only the queued ticket matters; a dispatched one slows the shutdown.
			if _, err := f.H.Client.Queue.Pause(f.Ctx); err != nil {
				t.Fatal(err)
			}

			res, err := f.H.Client.Reads.StartCleanupAgent(f.Ctx, ops.CleanupWriteRequest{Project: "proj"})
			if err != nil {
				t.Fatal(err)
			}
			written, err := filepath.Glob(filepath.Join(store, "proj", tickets.OneOffsEpic, "*"))
			if err != nil {
				t.Fatal(err)
			}
			if c.reason == "" {
				if res.Refused || res.Address == "" || len(written) == 0 {
					t.Errorf("cleanup agent = %+v, written %v, want a queued ticket", res, written)
				}
				return
			}
			if !res.Refused || res.Reason != c.reason || res.Message != c.message {
				t.Errorf("cleanup agent = %+v, want refusal %s %q", res, c.reason, c.message)
			}
			if len(written) != 0 {
				t.Errorf("one-off written: %v", written)
			}
		})
	}
}

// addIdleBranch adds an old unmerged branch, which only the cleanup agent can
// decide.
func addIdleBranch(t *testing.T, repo, branch string) {
	t.Helper()
	old := time.Now().Add(-30 * 24 * time.Hour).Format(time.RFC3339)
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+old, "GIT_COMMITTER_DATE="+old)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("switch", "-c", branch)
	git("commit", "--allow-empty", "-m", branch)
	git("switch", "-")
}

func logOutClaude(s *claudefake.State) { s.LoggedIn, s.API = false, claudefake.APILoggedOut }

func lockKeychain(s *claudefake.State) { s.KeychainExit = 36 }

// revokeLogin makes the test request fail with a 401 while the status still says
// logged in, and changes the expiry so that the next check tests.
func revokeLogin(s *claudefake.State) {
	expires := time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC)
	s.API, s.LoginExpiresAt = claudefake.APIRefresh401, &expires
}

// allowedStates are the login states that refuse none of the paths below.
var allowedStates = []struct {
	name  string
	block func(*claudefake.State)
	state claudeauth.State
}{
	{"logged out", logOutClaude, claudeauth.StateLoggedOut},
	{"keychain locked", lockKeychain, claudeauth.StateLocked},
	{"unclear", revokeLogin, claudeauth.StateUnclear},
}

func TestClaudeStartRefusal_QueuedWorkIsAllowed(t *testing.T) {
	t.Parallel()
	for _, c := range allowedStates {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			// The login checks find claudefake through LookPath; sessions and the
			// command probe find this TUI fake on PATH, never a real claude.
			bin, home := t.TempDir(), t.TempDir()
			commands := filepath.Join(t.TempDir(), "commands.json")
			if err := os.WriteFile(commands, []byte(`{"entries":[{"name":"myskill"}]}`), 0o644); err != nil {
				t.Fatal(err)
			}
			script := "#!/bin/sh\nexport " + agentfake.TUIEnv + "=1 " + agentfake.CommandsFileEnv + "='" + commands + "'\nexec '" + os.Args[0] + "' \"$@\"\n"
			if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			fake := claudefake.New(t)
			h, repo := rigs.StartOneOffHarness(t, servertest.WithTestHolder(), servertest.WithClaudeLogin(fake),
				servertest.WithDefaultHarness("claude"),
				servertest.WithEnv("PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "HOME="+home, "CLAUDE_CONFIG_DIR="+filepath.Join(home, ".claude")))
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			t.Cleanup(cancel)
			waitClaudeLogin(t, h, claudeauth.StateLoggedIn)
			fake.Update(c.block)
			waitClaudeLogin(t, h, c.state)

			oneOff, err := h.Client.Queue.OneOff(ctx, wire.OneOffRequest{Prompt: "do it", Project: "proj"})
			if err != nil || oneOff.Refused || oneOff.Address == "" {
				t.Errorf("one-off = %+v, %v, want a queued ticket", oneOff, err)
			}

			sched, err := h.Client.Schedules.Create(ctx, ops.ScheduleCreateRequest{Name: "Nightly", Prompt: "check the logs",
				Days: []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}, Times: []string{"09:00"}, Project: "proj"})
			if err != nil || sched.Refused {
				t.Fatalf("schedule create = %+v, %v", sched, err)
			}
			run, err := h.Client.Schedules.RunNow(ctx, ops.ScheduleRunNowRequest{Project: "proj", Slug: sched.Schedule.Slug})
			if err != nil || run.Refused || run.Address == "" {
				t.Errorf("schedule run = %+v, %v, want a queued ticket", run, err)
			}

			list, err := h.Client.Sessions.Commands(ctx, "", "proj", repo, "claude", "")
			listed := slices.ContainsFunc(list.Entries, func(e wire.SessionCommandEntry) bool { return e.Name == "myskill" })
			if err != nil || list.Degraded || !listed {
				t.Errorf("commands = %+v, %v, want myskill listed", list, err)
			}

			// Logged out and locked refuse a new session: TestClaudeStartRefusal.
			if c.state != claudeauth.StateUnclear {
				return
			}
			res, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: repo, Harness: "claude"})
			if err != nil || res.Refused || res.Session == nil {
				t.Errorf("create = %+v, %v, want a session", res, err)
			}
		})
	}
}

// Large: a login block could refuse to prompt, restart, resume or restore a session already live; only a real holder process and resumer show it.
func TestClaudeStartRefusal_LiveSessionIsAllowed(t *testing.T) {
	t.Parallel()
	for _, c := range allowedStates {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			fake := claudefake.New(t)
			f := rigs.StartLaunchSession(t, os.Getenv("PATH"), func(cfg *server.Config) {
				servertest.WithClaudeLogin(fake)(cfg)
				cfg.AgentsResumeOnStart = true
			})
			h, id := f.H, f.ID
			rigs.RegisterProj(t, h)
			dir := filepath.Join(h.SessionsDir, id)
			// waitUp waits for the session's current run to be past starting.
			waitUp := func() {
				t.Helper()
				servertest.WaitState(t, 15*time.Second, "the session up", func() (bool, string) {
					state := sessionState(t, h, id)
					return state != "" && state != wire.SessionStarting && state != wire.SessionExited, state
				})
				waitForHolder(t, dir)
			}
			runNumber := func() float64 {
				run, _ := readMeta(t, h, id)["run"].(float64)
				return run
			}

			f.WaitForUserRecord(t)
			waitClaudeLogin(t, h, claudeauth.StateLoggedIn)
			fake.Update(c.block)
			waitClaudeLogin(t, h, c.state)

			waitForSession(f.Ctx, t, h, f.Evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
			res, err := h.Client.Sessions.Prompt(f.Ctx, wire.SessionPromptRequest{ID: id, Text: "hello"})
			if err != nil || res.Refused {
				t.Fatalf("prompt = %+v, %v", res, err)
			}

			before := runNumber()
			server.ResumerOf(h.Server).RestartFresh(dir, id, "again")
			if run := runNumber(); run <= before {
				t.Fatalf("run after RestartFresh = %v, want above %v", run, before)
			}
			waitUp()

			if res, err = h.Client.Sessions.Stop(f.Ctx, id); err != nil || res.Refused {
				t.Fatalf("stop = %+v, %v", res, err)
			}
			waitForSession(f.Ctx, t, h, f.Evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
			if res, err = h.Client.Sessions.Resume(f.Ctx, id); err != nil || res.Refused {
				t.Fatalf("resume = %+v, %v", res, err)
			}
			waitUp()

			before = runNumber()
			if err := h.Stop(); err != nil {
				t.Fatal(err)
			}
			child := servertest.KillHolder(t, h, id)
			if err := syscall.Kill(-child, syscall.SIGKILL); err != nil {
				t.Fatal(err)
			}
			h.Restart(t)
			servertest.WaitState(t, 15*time.Second, "the restore at server start", func() (bool, string) {
				run := runNumber()
				return run > before, fmt.Sprintf("run %v, session %s", run, sessionState(t, h, id))
			})
			waitUp()
		})
	}
}

func sessionState(t *testing.T, h *servertest.Harness, id string) string {
	t.Helper()
	snap, err := h.Client.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range snap.Sessions {
		if s.ID == id {
			return s.Status.State
		}
	}
	return ""
}

func waitClaudeLogin(t *testing.T, h *servertest.Harness, want claudeauth.State) {
	t.Helper()
	servertest.WaitState(t, 10*time.Second, "login state "+string(want), func() (bool, string) {
		s := h.Server.ClaudeLogin().Status()
		return s.Known && s.State == want, string(s.State)
	})
}
