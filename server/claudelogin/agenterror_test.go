package claudelogin_test

import (
	"testing"
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/claudefake"
)

// onlyReports keeps the schedule out, so that only a report starts a check.
func onlyReports(c *server.Config) {
	c.ClaudeLogin.CheckInterval, c.ClaudeLogin.BlockedCheckInterval = time.Hour, time.Hour
}

func agentError(key, name, code string, status int) claudeauth.AgentError {
	return claudeauth.NewAgentError("transcript.jsonl", key, name, code, status, time.Time{})
}

var loginFailed = agentError("line-1", "authentication_failed", "", 401)

// Large: a unit test cannot see that a real agent error starts exactly one login test through the running timer and runner.
func TestClaudeLoginAgentErrorStartsOneTest(t *testing.T) {
	fake := claudefake.New(t)
	h := start(t, fake, onlyReports)
	waitState(t, h, claudelogin.StateLoggedIn)
	logOut(fake, claudefake.APILoggedOut)

	if !h.Server.ClaudeLogin().ReportAgentError(loginFailed) {
		t.Fatal("a new login error was not fresh")
	}

	waitState(t, h, claudelogin.StateLoggedOut)
	assertTests(t, fake, 1)
}

// Large: a unit test cannot see the same agent error being acted on twice across repeated ticks of the real loop.
func TestClaudeLoginAgentErrorIsActedOnOnce(t *testing.T) {
	fake := claudefake.New(t)
	h := start(t, fake, onlyReports)
	waitState(t, h, claudelogin.StateLoggedIn)
	login := h.Server.ClaudeLogin()
	if !login.ReportAgentError(loginFailed) {
		t.Fatal("a new login error was not fresh")
	}
	// The success is saved after the key, so that save must keep the key.
	servertest.WaitFor(t, wait, "the test request's success", func() bool { return login.Snapshot().Successes == 1 })

	if login.ReportAgentError(loginFailed) {
		t.Fatal("the same key was fresh again")
	}
	assertTests(t, fake, 1)

	h.Restart(t)
	if h.Server.ClaudeLogin().ReportAgentError(loginFailed) {
		t.Fatal("the same key was fresh after a restart")
	}
	assertTests(t, fake, 1)
}

func TestClaudeLoginAgentErrorIgnoresOtherErrors(t *testing.T) {
	fake := claudefake.New(t)
	h := start(t, fake, onlyReports)
	waitState(t, h, claudelogin.StateLoggedIn)

	others := map[string]claudeauth.AgentError{
		"403":                  agentError("line-1", "authentication_failed", "", 403),
		"network_edge_blocked": agentError("line-2", "authentication_failed", "network_edge_blocked", 401),
	}
	for name, e := range others {
		if h.Server.ClaudeLogin().ReportAgentError(e) {
			t.Fatalf("%s was taken as a login error", name)
		}
	}
	assertTests(t, fake, 0)
}

func TestClaudeLoginAgentErrorSaveErrorFindsALockedKeychain(t *testing.T) {
	fake := claudefake.New(t)
	h := start(t, fake, onlyReports, onChannels)
	// Known before the lock, else the first check finds it by itself.
	waitState(t, h, claudelogin.StateLoggedIn)
	fake.Update(func(s *claudefake.State) { s.KeychainExit = 36 })

	if !h.Server.ClaudeLogin().ReportAgentError(agentError("line-1", "", "oauth_refresh_store_refused", 0)) {
		t.Fatal("a save error was not fresh")
	}

	waitState(t, h, claudelogin.StateLocked)
	// A second check of the same lock must not send it again.
	checkAgain(t, h.Server.ClaudeLogin())
	waitNotices(t, h, lockedNotice)
	assertTests(t, fake, 0)
}
