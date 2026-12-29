package banners_test

import (
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/claudefake"
)

// sessionPushes drops the login's own notices, which go to the same sender.
func sessionPushes(sent []servertest.Push, tag string) (got []servertest.Push) {
	for _, p := range sent {
		if p.Tag == tag {
			got = append(got, p)
		}
	}
	return got
}

// quietSessionPushes waits out the banner delay and fails unless the session
// has sent exactly want pushes.
func quietSessionPushes(t *testing.T, f rigs.PromptFixture, want int) {
	t.Helper()
	if got := sessionPushes(waitPushes(f.H, 0), "session:"+f.ID); len(got) != want {
		t.Fatalf("session pushes = %+v, want %d", got, want)
	}
}

// waitLoginAlerts waits for the want'th session push, past the test request,
// and checks every one is the login alert.
func waitLoginAlerts(t *testing.T, f rigs.PromptFixture, want int) {
	t.Helper()
	tag := "session:" + f.ID
	if !servertest.Poll(loginDetectWait, func() bool { return len(sessionPushes(f.H.Pushes.Sent(), tag)) >= want }) {
		t.Fatalf("session pushes = %+v, want %d", f.H.Pushes.Sent(), want)
	}
	quietSessionPushes(t, f, want)
	for _, p := range sessionPushes(f.H.Pushes.Sent(), tag) {
		if p.Body != "Claude login error" || !p.Urgent {
			t.Errorf("push = %+v, want the urgent login alert", p)
		}
	}
}

func TestSessionLoginAlert_BlockingLoginSendsNone(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		line  string
		setup func(*claudefake.State)
		want  claudelogin.State
	}{
		"logged out":      {apiErrorNoStatus, func(*claudefake.State) {}, claudelogin.StateLoggedOut},
		"locked keychain": {apiErrorSave, func(s *claudefake.State) { s.KeychainExit = 36 }, claudelogin.StateLocked},
	} {
		for kind, create := range map[string]wire.CreateSessionRequest{
			"chat":   {},
			"design": {Ticket: "proj:map"},
			"fix":    {FixOf: "proj:loop/01"},
		} {
			t.Run(name+"/"+kind, func(t *testing.T) {
				t.Parallel()
				f, fake := startLoginDetect(t, create, withAlerts(true, true))
				fake.Update(tc.setup)

				turn(t, f, tc.line)

				waitLoginState(t, f, tc.want)
				quietSessionPushes(t, f, 0)
			})
		}
		t.Run(name+"/triage", func(t *testing.T) {
			t.Parallel()
			f, fake := startLoginDetect(t, wire.CreateSessionRequest{}, withAlerts(true, true))
			makeTriage(t, f)
			fake.Update(tc.setup)

			turn(t, f, tc.line)

			waitLoginState(t, f, tc.want)
			quietSessionPushes(t, f, 0)
		})
	}
}

// Large: a repeated error line sending a second alert across turns only shows with a real session, transcript and login watcher.
func TestSessionLoginAlert_OnePerErrorLine(t *testing.T) {
	t.Parallel()
	f, fake := startLoginDetect(t, wire.CreateSessionRequest{}, withAlerts(true, true))
	fake.Update(func(s *claudefake.State) { s.API = claudefake.APIOK })

	turn(t, f, apiErrorNoStatus)
	waitLoginAlerts(t, f, 1)

	turn(t, f, apiErrorNoStatus)
	quietSessionPushes(t, f, 1)

	turn(t, f, apiErrorNoStatus, apiErrorSecond)
	waitLoginAlerts(t, f, 2)
}

// Large: the alert could go out before the slow login test request answers; only a running login watcher and session show it.
func TestSessionLoginAlert_WaitsForTheTestRequest(t *testing.T) {
	t.Parallel()
	f, fake := startLoginDetect(t, wire.CreateSessionRequest{}, withAlerts(true, true),
		func(c *server.Config) { c.ClaudeLogin.TestTimeout = 5 * time.Second })
	rigs.HangTests(fake)

	turn(t, f, apiErrorNoStatus)

	waitTestRequests(t, fake, 1)
	quietSessionPushes(t, f, 0)
	waitLoginAlerts(t, f, 1)
}

// Large: an API-key login could send a test request and alert late or not at all; only a real session and login watcher show it.
func TestSessionLoginAlert_NotApplicableSendsAtOnce(t *testing.T) {
	t.Parallel()
	f, fake := startLoginDetect(t, wire.CreateSessionRequest{}, withAlerts(true, true))
	fake.Update(func(s *claudefake.State) { s.AuthMethod = "api_key" })
	waitLoginState(t, f, claudelogin.StateNotApplicable)

	turn(t, f, apiErrorNoStatus)

	waitLoginAlerts(t, f, 1)
	assertTestRequests(t, fake, 0)
}

// Large: a queue ticket run's login error could send a session alert; only the scheduler, an agent turn and the login watcher together show it.
func TestSessionLoginAlert_QueueAgentSendsNone(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		rigs.CommitAndEndWith(t, rigs.APIError401), rigs.WatchLogin(fake), withAlerts(true, true))
	rigs.WaitLoginKnown(t, f.H)
	// A logout known during the run would hold the ticket and replay its turn.
	rigs.HangTests(fake)

	f.RunEpic(t, wire.EventRootCompleted)
	fake.Update(func(s *claudefake.State) { s.API = claudefake.APILoggedOut })

	servertest.WaitState(t, loginDetectWait, "login logged out", func() (bool, string) {
		s := f.H.Server.ClaudeLogin().Status().State
		return s == claudelogin.StateLoggedOut, string(s)
	})
	for _, p := range waitPushes(f.H, 0) {
		if strings.HasPrefix(p.Tag, "session:") {
			t.Errorf("push = %+v, want no session push", p)
		}
	}
}
