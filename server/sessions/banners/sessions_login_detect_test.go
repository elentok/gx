package banners_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/claudefake"
)

const (
	loginDetectWait = 10 * time.Second
	// A second login error, with its own uuid.
	apiErrorSecond   = `{"type":"assistant","uuid":"e5","isApiErrorMessage":true,"error":"authentication_failed","timestamp":"2026-01-01T10:00:05Z"}`
	apiErrorSubagent = `{"type":"assistant","uuid":"s1","isSidechain":true,"isApiErrorMessage":true,"error":"authentication_failed","timestamp":"2026-01-01T10:00:06Z"}`
	apiErrorSave     = `{"type":"assistant","uuid":"s2","isApiErrorMessage":true,"error":"invalid_request","apiError":"oauth_refresh_store_refused","timestamp":"2026-01-01T10:00:07Z"}`
	turnDuration     = `{"type":"system","subtype":"turn_duration"}`
)

// startLoginDetect starts an idle session over a watched Claude login whose
// next test request fails. No page, chat poll or failure read happens.
func startLoginDetect(t *testing.T, create wire.CreateSessionRequest, opts ...func(*server.Config)) (rigs.PromptFixture, *claudefake.Fake) {
	t.Helper()
	fake := claudefake.New(t)
	f := rigs.StartPromptSessionAs(t, time.Second, create, append([]func(*server.Config){servertest.WithClaudeLogin(fake)}, opts...)...)
	servertest.WaitState(t, loginDetectWait, "a known Claude login", func() (bool, string) {
		s := f.H.Server.ClaudeLogin().Status()
		return s.Known, string(s.State)
	})
	fake.Update(func(s *claudefake.State) { s.API = claudefake.APILoggedOut })
	return f, fake
}

func testRequests(fake *claudefake.Fake) (n int) {
	for _, c := range fake.Calls() {
		if c.Program == "claude" && len(c.Args) > 0 && c.Args[0] == "-p" {
			n++
		}
	}
	return n
}

func waitLoginState(t *testing.T, f rigs.PromptFixture, want claudelogin.State) {
	t.Helper()
	servertest.WaitState(t, loginDetectWait, "login state "+string(want), func() (bool, string) {
		s := f.H.Server.ClaudeLogin().Status().State
		return s == want, string(s)
	})
}

func waitTestRequests(t *testing.T, fake *claudefake.Fake, want int) {
	t.Helper()
	if !servertest.Poll(loginDetectWait, func() bool { return testRequests(fake) >= want }) {
		t.Fatalf("test requests = %d, want %d", testRequests(fake), want)
	}
}

func assertTestRequests(t *testing.T, fake *claudefake.Fake, want int) {
	t.Helper()
	if got := testRequests(fake); got != want {
		t.Fatalf("test requests = %d, want %d", got, want)
	}
}

// sessionStatus reports c and waits for the session to show state. It polls the
// snapshot, as a restart ends the fixture's event stream.
func sessionStatus(t *testing.T, f rigs.PromptFixture, report agentfake.Control, state string) {
	t.Helper()
	servertest.Report(t, f.Conv, report)
	servertest.WaitState(t, loginDetectWait, "session "+state, func() (bool, string) {
		sessions, err := f.H.Client.Sessions.List(f.Ctx)
		if err != nil {
			return false, err.Error()
		}
		for _, s := range sessions {
			if s.ID == f.ID {
				return s.Status.State == state, s.Status.State
			}
		}
		return false, "no session"
	})
}

// turn runs one turn that ends with the transcript holding lines.
func turn(t *testing.T, f rigs.PromptFixture, lines ...string) {
	t.Helper()
	sessionStatus(t, f, agentfake.Control{State: "working"}, wire.SessionWorking)
	servertest.WriteTranscript(t, f.Transcript, lines...)
	sessionStatus(t, f, agentfake.Control{State: "done"}, wire.SessionIdle)
}

// makeTriage turns a plain chat into a Triage session, which no route creates.
func makeTriage(t *testing.T, f rigs.PromptFixture) {
	t.Helper()
	meta := servertest.ReadMeta(t, f.H, f.ID)
	meta["flow"], meta["flow_key"] = "triage", "proj"
	data, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.H.SessionsDir, f.ID, "meta.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeLoginDetectEverySessionKind(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		create wire.CreateSessionRequest
		setup  func(*testing.T, rigs.PromptFixture)
	}{
		"plain chat": {},
		"design":     {create: wire.CreateSessionRequest{Ticket: "proj:map"}},
		"triage":     {setup: makeTriage},
		"fix agent":  {create: wire.CreateSessionRequest{FixOf: "proj:loop/01"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, fake := startLoginDetect(t, tc.create)
			if tc.setup != nil {
				tc.setup(t, f)
			}

			turn(t, f, apiErrorNoStatus)

			waitLoginState(t, f, claudelogin.StateLoggedOut)
			assertTestRequests(t, fake, 1)
		})
	}
}

func TestClaudeLoginDetectMissedTurn(t *testing.T) {
	t.Parallel()
	f, fake := startLoginDetect(t, wire.CreateSessionRequest{})
	sessionStatus(t, f, agentfake.Control{State: "done"}, wire.SessionIdle)
	servertest.WriteTranscript(t, f.Transcript, apiErrorNoStatus)

	servertest.Report(t, f.Conv, agentfake.Control{State: agentfake.MissedTurnState})

	waitLoginState(t, f, claudelogin.StateLoggedOut)
	assertTestRequests(t, fake, 1)
	servertest.WaitState(t, loginDetectWait, "the session Unread", func() (bool, string) {
		sessions, err := f.H.Client.Sessions.List(f.Ctx)
		if err != nil {
			return false, err.Error()
		}
		for _, s := range sessions {
			if s.ID == f.ID {
				return s.Unread.Unread, "unread"
			}
		}
		return false, "no session"
	})
	if !servertest.ChatEventWithin(f.Evs, t, f.Transcript, f.ID, loginDetectWait, false) {
		t.Error("no chat-changed event after the missed turn")
	}
}

func TestClaudeLoginDetectOnExit(t *testing.T) {
	t.Parallel()
	f, fake := startLoginDetect(t, wire.CreateSessionRequest{})
	sessionStatus(t, f, agentfake.Control{State: "working"}, wire.SessionWorking)
	servertest.WriteTranscript(t, f.Transcript, apiErrorNoStatus)

	exitFake(t, f.Conv, 1)

	waitLoginState(t, f, claudelogin.StateLoggedOut)
	assertTestRequests(t, fake, 1)
}

func TestClaudeLoginDetectLineWrittenAfterIdle(t *testing.T) {
	t.Parallel()
	f, fake := startLoginDetect(t, wire.CreateSessionRequest{},
		func(c *server.Config) { c.TurnSettleTimeout = time.Minute })
	// The first error's test request shows the idle report's own read is over, so
	// only the settle step can find the second one.
	turn(t, f, apiErrorNoStatus)
	waitLoginState(t, f, claudelogin.StateLoggedOut)
	assertTestRequests(t, fake, 1)

	servertest.AppendLines(t, f.Transcript, apiErrorSecond, turnDuration)

	waitTestRequests(t, fake, 2)
}

func TestClaudeLoginDetectIgnoresASubagentLine(t *testing.T) {
	t.Parallel()
	f, fake := startLoginDetect(t, wire.CreateSessionRequest{})
	turn(t, f, reply, apiErrorSubagent)
	// A second idle shows the first one's read is over.
	turn(t, f, reply, apiErrorSubagent)
	assertTestRequests(t, fake, 0)

	turn(t, f, reply, apiErrorSubagent, apiErrorNoStatus)

	waitLoginState(t, f, claudelogin.StateLoggedOut)
	assertTestRequests(t, fake, 1)
}

func TestClaudeLoginDetectOneLineStartsOneTest(t *testing.T) {
	t.Parallel()
	f, fake := startLoginDetect(t, wire.CreateSessionRequest{})
	turn(t, f, apiErrorNoStatus)
	waitLoginState(t, f, claudelogin.StateLoggedOut)
	turn(t, f, apiErrorNoStatus)
	f.H.Restart(t)
	waitLoginState(t, f, claudelogin.StateLoggedOut)
	turn(t, f, apiErrorNoStatus)
	turn(t, f, apiErrorNoStatus)
	assertTestRequests(t, fake, 1)

	turn(t, f, apiErrorNoStatus, apiErrorSecond)

	// A repeat that had started a test of its own would make this three.
	waitTestRequests(t, fake, 2)
	assertTestRequests(t, fake, 2)
}

func TestClaudeLoginDetectSaveErrorWithALockedKeychain(t *testing.T) {
	t.Parallel()
	f, fake := startLoginDetect(t, wire.CreateSessionRequest{}, func(c *server.Config) {
		c.ClaudeLogin.CheckInterval, c.ClaudeLogin.BlockedCheckInterval = time.Hour, time.Hour
	})
	fake.Update(func(s *claudefake.State) { s.KeychainExit = 36 })

	turn(t, f, apiErrorSave)

	waitLoginState(t, f, claudelogin.StateLocked)
	assertTestRequests(t, fake, 0)
}
