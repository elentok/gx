package loginflows_test

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/testutil/claudefake"
)

// reattachFake is a fake a restarted server can take over. An agent whose
// session was dropped answers with the gone verdict.
type reattachFake struct {
	rigs.NamedFake
	gone nativerunner.Verdict
}

func (r reattachFake) Reattach(label string) (agentrunner.Session, nativerunner.Verdict, error) {
	if s, ok, _ := r.Find(label); ok {
		return s, nativerunner.VerdictLive, nil
	}
	return agentrunner.Session{Label: label, ID: "gone"}, r.gone, nil
}

// The two verdicts a restarted server can give a gone agent: each is settled on
// its own path when no hold keeps the run.
var goneVerdicts = map[string]nativerunner.Verdict{
	"pty":      nativerunner.VerdictDied,
	"headless": nativerunner.VerdictFinished,
}

// checkStillLoggedOut has the login tested and found logged out.
func (g resumeRig) checkStillLoggedOut(t *testing.T) {
	t.Helper()
	g.fake.Update(func(s *claudefake.State) { s.API = claudefake.APILoggedOut })
	// A check can join a test request begun before the change.
	servertest.WaitState(t, rigs.DetectWait, "a logged-out login", func() (bool, string) {
		_, err := g.f.H.Server.ClaudeLogin().CheckAgain(g.ctx)
		state := g.f.H.Server.ClaudeLogin().Status().State
		return err == nil && state == claudelogin.StateLoggedOut, fmt.Sprintf("%s, %v", state, err)
	})
}

// cutOffWait holds the first server's wait for good once cut, so only the
// restarted server acts on what happens in between. A server stop ends held
// waits only.
type cutOffWait struct {
	reattachFake
	cut *atomic.Bool
	end <-chan struct{}
}

func (r cutOffWait) Wait(s agentrunner.Session, states []agentrunner.State, timeout time.Duration) (agentrunner.Status, error) {
	st, err := r.reattachFake.Wait(s, states, timeout)
	if r.cut.Load() {
		<-r.end
		runtime.Goexit()
	}
	return st, err
}

// Large: a turn that ended on the error while gx was down could be merged or paused; only a real restart takes
// the reattach path that reads it.
func TestClaudeLoginRestartAfterAQueueTurnEndedOnTheLoginError(t *testing.T) {
	t.Parallel()
	var cfg *server.Config
	var cut atomic.Bool
	end := make(chan struct{})
	var restarted reattachFake
	g := startResumeRig(t, "headless", func(r rigs.NamedFake) agentrunner.Runner {
		restarted = reattachFake{r, goneVerdicts["headless"]}
		return cutOffWait{restarted, &cut, end}
	}, func(c *server.Config) { cfg = c })
	t.Cleanup(func() { close(end) })

	g.f.H.RestartAfter(t, func() {
		cut.Store(true)
		servertest.CommitWork(t, g.turn(queueLabel), "01")
		g.r.SetTurnError(queueLabel, claudeauth.AgentError{Key: "e1", Name: "authentication_error", Status: 401})
		g.r.StopAll()
		servertest.WithRunner(restarted)(cfg)
	})
	rigs.WaitLoginKnown(t, g.f.H)
	g.evs = g.f.Subscribe(g.ctx, t)

	ticket := g.f.TicketFile(t, "01")
	servertest.WaitState(t, rigs.DetectWait, "a hold, a pause or a merge", func() (bool, string) {
		run, _ := g.f.H.Server.Registry().Tracked(heldAddress)
		body := servertest.ReadFile(t, ticket)
		return run.LoginHold != nil || !strings.Contains(body, "status: claimed"), body
	})
	assertHeld(t, g.f.H, heldAddress, ticket, "authentication_error")
	assertUnmerged(t, g.f)

	failThenKeepHeld(g.ctx, t, g.f.H, g.fake, claudefake.APILoggedOut, claudelogin.StateLoggedOut)
	succeedTest(g.ctx, t, g.f.H, g.fake)
	servertest.WaitState(t, rigs.DetectWait, "the resumed agent's continue", func() (bool, string) {
		got := strings.Join(g.r.ResumeIDs(queueLabel), ",") + " | " + strings.Join(g.r.Prompts(queueLabel), ",")
		return got == ",session-1 | continue", got
	})
	rigs.ReportFinished(t, g.f, "01")
	g.completes(t, queueLabel)
}

// Large: a restart could lose the hold, its spent try or its released slot, or send while logged out; only a
// real restart rebuilds the hold from the saved run.
func TestClaudeLoginRestartWhileLoggedOutKeepsTheHold(t *testing.T) {
	t.Parallel()
	for _, runner := range resumingRunners {
		for _, agent := range []string{"live", "dead", "live, login back", "dead, login back"} {
			t.Run(runner.name+"/"+agent, func(t *testing.T) {
				t.Parallel()
				dead := strings.HasPrefix(agent, "dead")
				// The login comes back while the server is down.
				back := strings.HasSuffix(agent, "login back")
				var cfg *server.Config
				// The second delay never ends, so the hold stays at one spent try.
				g := startResumeRig(t, runner.name, func(r rigs.NamedFake) agentrunner.Runner {
					return reattachFake{r, goneVerdicts[runner.name]}
				}, func(c *server.Config) {
					cfg = c
					c.ClaudeLogin.RetryDelays = []time.Duration{time.Millisecond, time.Hour}
					c.WaitingSlotGrace, c.MaxReleasedAgents = time.Millisecond, 1
				})
				fail := func(key string) {
					g.r.SetTurnError(queueLabel, claudeauth.AgentError{Key: key, Name: "authentication_error", Status: 401})
					if dead {
						runner.die(g.r, queueLabel)
					} else {
						g.r.SetState(queueLabel, agentrunner.StateIdle, "")
					}
				}
				// sends is every start and the latest agent's prompts.
				sends := func() string {
					return strings.Join(g.r.ResumeIDs(queueLabel), ",") + " | " + strings.Join(g.r.Prompts(queueLabel), ",")
				}
				waitSends := func(want string) {
					t.Helper()
					servertest.WaitState(t, rigs.DetectWait, "the sends "+want, func() (bool, string) {
						got := sends()
						return got == want, got
					})
				}
				first := g.r.Prompts(queueLabel)[0]
				// A live agent is prompted in place, a dead one is resumed.
				afterOne, afterTwo := " | "+first+",continue", " | "+first+",continue,continue"
				if dead {
					afterOne, afterTwo = ",session-1 | continue", ",session-1,session-2 | continue"
				}

				fail("e1")
				rigs.WaitHolds(t, g.f, events.LoginHeld, 1)
				g.fake.Update(func(s *claudefake.State) { s.API = claudefake.APIOK })
				waitSends(afterOne)
				fail("e2")
				servertest.WaitState(t, rigs.DetectWait, "a second hold with one spent try", func() (bool, string) {
					run, _ := g.f.H.Server.Registry().Tracked(heldAddress)
					h := run.LoginHold
					return h != nil && !h.Working && h.Tries == 1 && run.SlotReleased, sends()
				})
				// A start tests the login when auth status turns to logged in.
				g.fake.Update(func(s *claudefake.State) { s.LoggedIn = !back })
				g.checkStillLoggedOut(t)
				finish := func() {
					servertest.CommitWork(t, g.turn(queueLabel), "01")
					rigs.ReportFinished(t, g.f, "01")
					g.completes(t, queueLabel)
				}

				g.f.H.RestartAfter(t, func() {
					// The old hold must end first, else it sees the dropped session.
					if !g.f.H.Server.WaitSettled(10 * time.Second) {
						t.Fatal("the held run did not end with the server")
					}
					if dead {
						g.r.StopAll()
					}
					// No new release can happen, so a released slot was a saved one.
					cfg.WaitingSlotGrace = time.Hour
					if back {
						g.fake.Update(func(s *claudefake.State) { s.LoggedIn, s.API = true, claudefake.APIOK })
					}
				})
				rigs.WaitLoginKnown(t, g.f.H)
				g.evs = g.f.Subscribe(g.ctx, t)
				if back {
					waitSends(afterTwo)
					finish()
					return
				}
				g.checkStillLoggedOut(t)

				// The server reclaims after it starts to answer.
				servertest.WaitState(t, rigs.DetectWait, "the reclaimed run with one try and a released slot", func() (bool, string) {
					run, ok := g.f.H.Server.Registry().Tracked(heldAddress)
					held := run.LoginHold != nil && run.LoginHold.Tries == 1 && run.SlotReleased
					return held, fmt.Sprintf("tracked %v, hold %+v, released %v", ok, run.LoginHold, run.SlotReleased)
				})
				if body := servertest.ReadFile(t, g.f.TicketFile(t, "01")); !strings.Contains(body, "status: claimed") {
					t.Fatalf("held ticket is not claimed:\n%s", body)
				}
				want := []string{string(events.LoginHeld), string(events.LoginHeld)}
				if got := loginEvents(t, g.f.H, servertest.SchedEpic); !slices.Equal(got, want) {
					t.Fatalf("run log = %v, want %v", got, want)
				}
				if got := sends(); got != afterOne {
					t.Fatalf("sends while logged out = %q, want %q", got, afterOne)
				}

				// Exactly one more send: nothing slipped out while logged out.
				succeedTest(g.ctx, t, g.f.H, g.fake)
				waitSends(afterTwo)
				finish()
			})
		}
	}
}
