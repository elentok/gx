package webflows

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/claudelogin"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/claudefake"
	"github.com/elentok/gx/testutil/gxfixture/fixturectl"
)

func TestClaudeLogin_BlockedShapesHoldClaudeWork(t *testing.T) {
	t.Parallel()
	for shape, state := range map[string]claudelogin.ClaudeLoginState{
		"logged-out": claudelogin.ClaudeLoginStateLoggedOut,
		"locked":     claudelogin.ClaudeLoginStateKeychainLocked,
	} {
		t.Run(shape, func(t *testing.T) {
			t.Parallel()
			r := startWith(t, "claude-login", nil, "--shape", shape)
			web := r.Web(t)

			// No poll: the state must hold when the fixture prints its output.
			var snap wire.Snapshot
			web.Get(t, "/v1/snapshot", &snap)
			if snap.ClaudeLogin == nil || snap.ClaudeLogin.State != state {
				t.Fatalf("claude_login = %+v, want state %s", snap.ClaudeLogin, state)
			}

			// login-epic is queued first, so a running Codex agent means the queue
			// has already passed over the Claude one.
			snap = r.waitSnapshot(t, web, "the codex agent working", func(s wire.Snapshot) bool {
				return slices.ContainsFunc(s.Sessions, func(i wire.SessionInfo) bool {
					return i.Name == "codex-epic-iter-01" && i.Status.State == "working"
				})
			})
			for _, s := range snap.Sessions {
				if s.Name == "login-epic-iter-01" || s.Name == "login-epic-iter-02" {
					t.Errorf("Claude ticket agent %s runs under a %s login", s.Name, state)
				}
			}
			for _, addr := range []string{"demo:login-epic/01", "demo:login-epic/02"} {
				if got := r.TicketStatus(t, addr); got != "open" {
					t.Errorf("%s status = %q, want open (unclaimed)", addr, got)
				}
			}

			if shape == "logged-out" {
				r.claude(t, "auth-method", "missing")
				r.claude(t, "advance", "5m")
				r.waitSnapshot(t, web, "no claude_login without a claude program", func(s wire.Snapshot) bool {
					return s.ClaudeLogin == nil
				})
			}
		})
	}
}

func TestClaudeLogin_EndingShapeWarnsBeforeTheEnd(t *testing.T) {
	t.Parallel()
	r := startWith(t, "claude-login", nil, "--shape", "ending")

	var snap wire.Snapshot
	r.Web(t).Get(t, "/v1/snapshot", &snap)
	login := snap.ClaudeLogin
	if login == nil || login.State != claudelogin.ClaudeLoginStateLoggedIn || login.ExpiresAt == nil ||
		login.Warning == nil || login.Warning.Phase != claudelogin.ClaudeWarningPhaseBefore {
		t.Fatalf("claude_login = %+v, want logged in with a warning before the end", login)
	}
	tenDays := time.Now().AddDate(0, 0, 10)
	if login.ExpiresAt.Sub(tenDays).Abs() > time.Hour {
		t.Fatalf("expires_at = %v, want about %v", login.ExpiresAt, tenDays)
	}
}

func TestClaudeLogin_NoSubscriptionShapeShowsNoLogin(t *testing.T) {
	t.Parallel()
	r := startWith(t, "claude-login", nil, "--shape", "no-subscription")

	var snap wire.Snapshot
	r.Web(t).Get(t, "/v1/snapshot", &snap)
	if snap.ClaudeLogin != nil {
		t.Fatalf("claude_login = %+v, want it omitted for an API key", snap.ClaudeLogin)
	}
	// An unread login is omitted too, so check that the server did read it.
	if !testutil.Poll(r.BudgetLeft(), 100*time.Millisecond, func() bool {
		return countCalls(t, r.ClaudeLogin.CallsFile, "claude", "auth", "status") > 0
	}) {
		t.Fatal("the server never read the auth status")
	}
}

// api-key goes last: it stops all later login checks, as auth-method missing
// does in the logged-out shape.
func TestClaudeLogin_ControlActionsChangeTheRunningServer(t *testing.T) {
	t.Parallel()
	r := start(t, "claude-login")
	web := r.Web(t)
	step := func(what string, ok func(*claudelogin.ClaudeLogin) bool, actions ...[2]string) {
		t.Helper()
		for _, a := range actions {
			r.claude(t, a[0], a[1])
		}
		// The advance makes the next periodic check due now.
		r.claude(t, "advance", "5m")
		r.waitSnapshot(t, web, what, func(s wire.Snapshot) bool { return ok(s.ClaudeLogin) })
	}
	inState := func(state claudelogin.ClaudeLoginState) func(*claudelogin.ClaudeLogin) bool {
		return func(l *claudelogin.ClaudeLogin) bool { return l != nil && l.State == state }
	}
	testRequests := func() int {
		return countCalls(t, r.ClaudeLogin.CallsFile, "claude", "-p", "Reply ok")
	}

	if n := testRequests(); n != 0 {
		t.Fatalf("test requests at the start = %d, want 0", n)
	}
	step("logged out", inState(claudelogin.ClaudeLoginStateLoggedOut),
		[2]string{"login", "logged-out"}, [2]string{"api", claudefake.APILoggedOut})
	if n := testRequests(); n != 1 {
		t.Fatalf("test requests after the logout = %d, want 1", n)
	}
	step("logged in again", inState(claudelogin.ClaudeLoginStateLoggedIn),
		[2]string{"api", claudefake.APIOK}, [2]string{"login", "ok"})
	step("a warning for a login ending soon", func(l *claudelogin.ClaudeLogin) bool {
		return l != nil && l.Warning != nil && l.Warning.Phase == claudelogin.ClaudeWarningPhaseBefore
	}, [2]string{"login-ends", "5"})
	step("a locked keychain", inState(claudelogin.ClaudeLoginStateKeychainLocked),
		[2]string{"keychain", "locked"})
	step("logged in after the unlock", inState(claudelogin.ClaudeLoginStateLoggedIn),
		[2]string{"keychain", "unlocked"})
	step("no claude_login for an API key", func(l *claudelogin.ClaudeLogin) bool { return l == nil },
		[2]string{"auth-method", "api-key"})
}

// claude does what `gxfixture claude` does to this fixture.
func (r *running) claude(t *testing.T, action, value string) {
	t.Helper()
	if err := fixturectl.ApplyClaude(r.Output, action, value); err != nil {
		t.Fatalf("claude %s %s: %v", action, value, err)
	}
}

func (r *running) waitSnapshot(t *testing.T, web *web, what string, ok func(wire.Snapshot) bool) wire.Snapshot {
	t.Helper()
	var snap wire.Snapshot
	if !testutil.Poll(r.BudgetLeft(), 100*time.Millisecond, func() bool {
		snap = wire.Snapshot{}
		web.Get(t, "/v1/snapshot", &snap)
		return ok(snap)
	}) {
		t.Fatalf("never saw %s; claude_login = %+v, sessions = %+v", what, snap.ClaudeLogin, snap.Sessions)
	}
	return snap
}

// countCalls counts the logged calls of program whose arguments start with args.
func countCalls(t *testing.T, path, program string, args ...string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for line := range bytes.Lines(data) {
		var c claudefake.Call
		if err := json.Unmarshal(line, &c); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		if c.Program == program && len(c.Args) >= len(args) && slices.Equal(c.Args[:len(args)], args) {
			n++
		}
	}
	return n
}
