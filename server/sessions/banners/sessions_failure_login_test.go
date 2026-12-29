package banners_test

import (
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/claudefake"
)

var (
	retryFailure     = wire.SessionFailure{Kind: "auth", Label: "Claude login error", Text: "Retry to continue.", Login: wire.FailureLoginRetry}
	loggedOutFailure = wire.SessionFailure{Kind: "auth", Label: "Claude is logged out", Text: "Log in to Claude, then Retry.", Login: wire.FailureLoginLoggedOut}
	lockedFailure    = wire.SessionFailure{Kind: "auth", Label: "The keychain on the gx Mac is locked", Text: "Unlock “login” in Keychain Access on the gx Mac, then Retry.", Login: wire.FailureLoginKeychainLocked}
	recoveredFailure = wire.SessionFailure{Kind: "auth", Label: "Claude login error", Text: "Claude login works again. Retry to continue.", Login: wire.FailureLoginRetry}
)

// waitFailureText waits for the auth failure to read want: the kind stays the
// same while the login state moves its text.
func waitFailureText(t *testing.T, f rigs.PromptFixture, want wire.SessionFailure) {
	t.Helper()
	servertest.WaitState(t, loginDetectWait, "failure "+want.Label+": "+want.Text, func() (bool, string) {
		list, chat := failureNow(f.Ctx, t, f.H, f.ID)
		if list == nil || chat == nil {
			return false, "no failure"
		}
		return *list == want && *chat == want, list.Label + ": " + list.Text
	})
}

// Large: the failure row could keep the wrong login text for the state; only a session turn, login watcher and test request together show it.
func TestSessionFailure_LoginRowFollowsTheState(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		line  string
		fake  func(*claudefake.State)
		state claudelogin.State
		want  wire.SessionFailure
	}{
		"logged out": {apiErrorNoStatus, func(*claudefake.State) {}, claudelogin.StateLoggedOut, loggedOutFailure},
		"locked":     {apiErrorSave, func(s *claudefake.State) { s.KeychainExit = 36 }, claudelogin.StateLocked, lockedFailure},
		// A test request that succeeds declares no logout.
		"no logout declared": {apiErrorNoStatus, func(s *claudefake.State) { s.API = claudefake.APIOK }, claudelogin.StateLoggedIn, retryFailure},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, fake := startLoginDetect(t, wire.CreateSessionRequest{})
			fake.Update(tc.fake)

			turn(t, f, tc.line)

			waitLoginState(t, f, tc.state)
			waitFailureText(t, f, tc.want)
		})
	}
}

func TestSessionFailure_LoginWorksAgainUntilALaterError(t *testing.T) {
	t.Parallel()
	f, fake := startLoginDetect(t, wire.CreateSessionRequest{}, func(c *server.Config) {
		// Only the CheckAgain below tests the login, so the later error cannot
		// declare a logout of its own before the assertion.
		c.ClaudeLogin.CheckInterval, c.ClaudeLogin.BlockedCheckInterval = time.Hour, time.Hour
	})
	turn(t, f, apiErrorNoStatus)
	waitFailureText(t, f, loggedOutFailure)
	fake.Update(func(s *claudefake.State) { s.API, s.LoggedIn = claudefake.APIOK, true })
	sent := servertest.Submitted(t, f.Conv)

	if _, err := f.H.Server.ClaudeLogin().CheckAgain(f.Ctx); err != nil {
		t.Fatal(err)
	}

	waitFailureText(t, f, recoveredFailure)
	if got := servertest.Submitted(t, f.Conv); got != sent {
		t.Errorf("submitted = %q after the recovery, want %q: gx sends nothing", got, sent)
	}
	turn(t, f, apiErrorNoStatus, apiErrorSecond)
	waitFailureText(t, f, retryFailure)
}
