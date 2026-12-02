package convflows_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/migratefail"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	loginwire "github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/testutil/claudefake"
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
		{"logged out", func(s *claudefake.State) { s.LoggedIn, s.API = false, claudefake.APILoggedOut },
			claudeauth.StateLoggedOut, loginwire.ReasonClaudeLoggedOut, "Claude is logged out"},
		{"keychain locked", func(s *claudefake.State) { s.KeychainExit = 36 },
			claudeauth.StateLocked, loginwire.ReasonClaudeKeychainLocked, "The keychain on the gx Mac is locked"},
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

			res, err = f.H.Client.Sessions.StartDesign(f.Ctx, wire.StartDesignRequest{Project: "proj", Backlog: "later-backlog"})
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

func waitClaudeLogin(t *testing.T, h *servertest.Harness, want claudeauth.State) {
	t.Helper()
	servertest.WaitState(t, 10*time.Second, "login state "+string(want), func() (bool, string) {
		s := h.Server.ClaudeLogin().Status()
		return s.Known && s.State == want, string(s.State)
	})
}
