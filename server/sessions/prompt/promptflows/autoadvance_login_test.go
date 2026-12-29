package promptflows_test

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/claudefake"
)

// loginCase is one way the fake login blocks and works again.
type loginCase struct {
	block, recover func(*claudefake.State)
	state          claudeauth.State
}

var (
	loggedOutLogin = loginCase{
		block:   func(s *claudefake.State) { s.LoggedIn, s.API = false, claudefake.APILoggedOut },
		recover: func(s *claudefake.State) { s.LoggedIn, s.API = true, claudefake.APIOK },
		state:   claudeauth.StateLoggedOut,
	}
	lockedLogin = loginCase{
		block:   func(s *claudefake.State) { s.KeychainExit = 36 },
		recover: func(s *claudefake.State) { s.KeychainExit = 0 },
		state:   claudeauth.StateLocked,
	}
)

// startCountingDown is a design session of the given harness with its run-end
// countdown held open, under the login checks.
func startCountingDown(t *testing.T, harnessName string) (*grillingFixture, *claudefake.Fake) {
	t.Helper()
	fake := claudefake.New(t)
	h, ctx, evs, id, conv, path := startGrillingSessionIn(t, "proj:map", storeWithMapStep(t, "spec"),
		servertest.WithClaudeLogin(fake), servertest.WithAutoAdvanceDelay(time.Minute), servertest.WithEnv(agentfake.ProgramInputEnv+"=1"))
	f := &grillingFixture{H: h, Ctx: ctx, Evs: evs, ID: id, Conv: conv, Path: path}
	waitLogin(t, f, claudeauth.StateLoggedIn)
	waitForHolder(t, filepath.Join(h.SessionsDir, id))
	writeAssistantMessage(t, path, runEndText)
	endTurn(t, f)
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.AutoAdvanceAt != nil })
	// The login only gates the claude harness, which the fake program is not, so
	// the session takes the name once its Continue is raised.
	renameHarness(t, f, harnessName)
	return f, fake
}

// renameHarness changes the session's saved harness and returns the old one.
func renameHarness(t *testing.T, f *grillingFixture, harnessName string) string {
	t.Helper()
	dir := filepath.Join(f.H.SessionsDir, f.ID)
	meta, err := sessions.ReadMeta(dir)
	if err != nil {
		t.Fatal(err)
	}
	old := meta.Harness
	meta.Harness = harnessName
	if err := sessions.WriteMeta(dir, meta); err != nil {
		t.Fatal(err)
	}
	return old
}

func waitLogin(t *testing.T, f *grillingFixture, state claudeauth.State) {
	t.Helper()
	servertest.WaitState(t, rigs.DetectWait, "the login "+string(state), func() (bool, string) {
		s := f.H.Server.ClaudeLogin().Status()
		return s.Known && s.State == state, string(s.State)
	})
}

func setLogin(t *testing.T, f *grillingFixture, fake *claudefake.Fake, edit func(*claudefake.State), state claudeauth.State) {
	t.Helper()
	fake.Update(edit)
	waitLogin(t, f, state)
}

func release(t *testing.T, f *grillingFixture) {
	t.Helper()
	if !f.H.Server.Prompt().ReleaseAutoAdvance(f.ID) {
		t.Fatal("no countdown to release")
	}
}

// startWaitingAdvance is a claude session whose countdown ended while the
// login blocked.
func startWaitingAdvance(t *testing.T, c loginCase) (*grillingFixture, *claudefake.Fake) {
	t.Helper()
	f, fake := startCountingDown(t, "claude")
	setLogin(t, f, fake, c.block, c.state)
	release(t, f)
	servertest.WaitState(t, 10*time.Second, "the waiting advance", func() (bool, string) {
		s := sessionSnapshot(t, f)
		return s.AutoAdvanceWaiting, s.Actionable.Reason
	})
	return f, fake
}

// waitSentOnce waits for the step and checks that it went out one time.
func waitSentOnce(t *testing.T, f *grillingFixture) {
	t.Helper()
	waitForSent(t, f, "/clear", "/gx-design proj:map")
	waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return !s.AutoAdvanceWaiting && s.Actionable.Reason == "" })
	if n := strings.Count(submitted(t, f.Conv), strconv.Quote("/clear")); n != 1 {
		t.Errorf("/clear sent %d times, want 1", n)
	}
}

func assertNotSent(t *testing.T, f *grillingFixture) {
	t.Helper()
	if log := submitted(t, f.Conv); strings.Contains(log, strconv.Quote("/clear")) {
		t.Errorf("submitted = %q, want no step sent", log)
	}
}

func TestClaudeLogin_AdvanceWaitsAndSendsOnceTheLoginWorks(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]loginCase{"logged out": loggedOutLogin, "locked": lockedLogin} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, fake := startWaitingAdvance(t, c)
			assertNotSent(t, f)
			if s := sessionSnapshot(t, f); s.Actionable.Reason == "" {
				t.Errorf("session = %+v, want the Continue kept", s)
			}
			setLogin(t, f, fake, c.recover, claudeauth.StateLoggedIn)
			waitSentOnce(t, f)
		})
	}
}

func TestClaudeLogin_WaitingAdvanceSurvivesARestart(t *testing.T) {
	t.Parallel()
	for name, recoverWhileDown := range map[string]bool{"recovers after the start": false, "recovers while gx is down": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, fake := startWaitingAdvance(t, lockedLogin)
			if recoverWhileDown {
				// The saved login state still says locked at the start, so the
				// send comes from the first check's recovery.
				f.H.RestartAfter(t, func() { fake.Update(lockedLogin.recover) })
			} else {
				f.H.Restart(t)
				waitLogin(t, f, claudeauth.StateLocked)
				if s := sessionSnapshot(t, f); !s.AutoAdvanceWaiting {
					t.Errorf("session = %+v, want it still waiting", s)
				}
				assertNotSent(t, f)
				fake.Update(lockedLogin.recover)
			}
			waitLogin(t, f, claudeauth.StateLoggedIn)
			waitUntil(t, "the step sent", func() bool { return strings.Contains(submitted(t, f.Conv), strconv.Quote("/gx-design proj:map")) })
			if n := strings.Count(submitted(t, f.Conv), strconv.Quote("/clear")); n != 1 {
				t.Errorf("/clear sent %d times, want 1", n)
			}
		})
	}
}

func TestClaudeLogin_APersonEndsTheWait(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(*testing.T, *grillingFixture){
		"typed message": func(t *testing.T, f *grillingFixture) {
			// The prompt route refuses a harness this server has no chat reader for.
			renameHarness(t, f, string(agentfake.HarnessKind))
			res, err := f.H.Client.Sessions.Prompt(f.Ctx, wire.SessionPromptRequest{ID: f.ID, Text: "hold on"})
			if err != nil || res.Refused {
				t.Fatalf("prompt = %+v, %v", res, err)
			}
			waitForSent(t, f, "hold on")
		},
		"switched off": func(t *testing.T, f *grillingFixture) {
			res, err := f.H.Client.Sessions.SetAutoAdvance(f.Ctx, f.ID, false)
			if err != nil || res.Refused {
				t.Fatalf("switch off = %+v, %v", res, err)
			}
		},
		"cancelled": func(t *testing.T, f *grillingFixture) {
			res, err := f.H.Client.Sessions.CancelAutoAdvance(f.Ctx, f.ID)
			if err != nil || res.Refused {
				t.Fatalf("cancel = %+v, %v", res, err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, fake := startWaitingAdvance(t, lockedLogin)
			end(t, f)
			waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return !s.AutoAdvanceWaiting })
			// The saved flag, which the wire hides once the Continue is gone.
			if meta := servertest.ReadMeta(t, f.H, f.ID); meta["auto_advance_waiting"] != nil {
				t.Errorf("meta = %v, want the wait dropped", meta)
			}
			setLogin(t, f, fake, lockedLogin.recover, claudeauth.StateLoggedIn)
			assertNotSent(t, f)
		})
	}
}

// Large: a logged-out Claude login could hold a Codex advance, or an unclear one a Claude advance, so the step is never sent; needs the live login checks and a real pty.
func TestClaudeLogin_AdvanceIsNotDelayed(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		harness string
		login   func(*claudefake.State)
		state   claudeauth.State
	}{
		"codex while logged out": {"codex", loggedOutLogin.block, claudeauth.StateLoggedOut},
		"claude while unclear": {"claude", func(s *claudefake.State) {
			expires := time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC)
			s.API, s.LoginExpiresAt = claudefake.APIRefresh401, &expires
		}, claudeauth.StateUnclear},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, fake := startCountingDown(t, tc.harness)
			setLogin(t, f, fake, tc.login, tc.state)
			release(t, f)
			waitSentOnce(t, f)
		})
	}
}
