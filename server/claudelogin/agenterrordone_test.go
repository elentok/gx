package claudelogin_test

import (
	"testing"

	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/testutil/claudefake"
)

func closed(done <-chan struct{}) bool {
	select {
	case <-done:
		return true
	default:
		return false
	}
}

// Large: a unit test cannot see the done signal firing before the started login test has finished.
func TestClaudeLoginAgentErrorDoneWaitsForTheTest(t *testing.T) {
	fake := claudefake.New(t)
	h := start(t, fake, onlyReports)
	waitState(t, h, claudelogin.StateLoggedIn)
	login := h.Server.ClaudeLogin()
	rigs.HangTests(fake)

	_, done := claudelogin.ReportAgentErrorDone(login, loginFailed)
	servertest.WaitFor(t, wait, "the test request", func() bool { return len(testRequests(fake)) == 1 })
	// A second error joins the running test.
	_, joined := claudelogin.ReportAgentErrorDone(login, agentError("line-2", "authentication_failed", "", 401))
	if servertest.Poll(quiet, func() bool { return closed(done) || closed(joined) }) {
		t.Fatal("done closed while the test request was running")
	}

	logOut(fake, claudefake.APILoggedOut)

	servertest.WaitFor(t, wait, "both reports to end", func() bool { return closed(done) && closed(joined) })
	if got := state(h); got != claudelogin.StateLoggedOut {
		t.Fatalf("state = %s when done closed, want logged out", got)
	}
	assertTests(t, fake, 1)
}

func TestClaudeLoginAgentErrorDoneClosesWhenTheKeychainIsLocked(t *testing.T) {
	fake := claudefake.New(t)
	h := start(t, fake, onlyReports)
	waitState(t, h, claudelogin.StateLoggedIn)
	fake.Update(func(s *claudefake.State) { s.KeychainExit = 36 })

	_, done := claudelogin.ReportAgentErrorDone(h.Server.ClaudeLogin(), loginFailed)

	servertest.WaitFor(t, wait, "the report to end", func() bool { return closed(done) })
	if got := state(h); got != claudelogin.StateLocked {
		t.Fatalf("state = %s when done closed, want locked", got)
	}
	assertTests(t, fake, 0)
}
