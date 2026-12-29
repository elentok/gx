package loginflows_test

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/procwatch"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/testutil/claudefake"
)

// starts is every start of the queue agent.
func (g resumeRig) starts() string { return strings.Join(g.r.ResumeIDs(queueLabel), ",") }

// unlock makes the login work again. It asks until the check passes, since one
// can join a check begun while the keychain was still locked.
func (g resumeRig) unlock(t *testing.T) {
	t.Helper()
	g.fake.Update(func(s *claudefake.State) { s.KeychainExit, s.API = 0, claudefake.APIOK })
	servertest.WaitState(t, rigs.DetectWait, "a working login", func() (bool, string) {
		out, err := g.f.H.Server.ClaudeLogin().CheckAgain(g.ctx)
		return err == nil && out == claudelogin.OutcomeOK, fmt.Sprintf("%s, %v", out, err)
	})
}

// restartGone gets the queue agent into a Login hold, restarts the server and
// loses the agent meanwhile. A working hold has had its "continue" sent and the
// keychain locks before the restart; a waiting one finds the login logged out.
func restartGone(t *testing.T, runner int, working bool) resumeRig {
	t.Helper()
	r := resumingRunners[runner]
	g := startResumeRig(t, r.name, func(f rigs.NamedFake) agentrunner.Runner {
		return reattachFake{f, goneVerdicts[r.name]}
	}, func(c *server.Config) {
		// The first "continue" follows a successful test with no release.
		c.ClaudeLogin.RetryDelays = []time.Duration{time.Millisecond, time.Millisecond}
	})
	block := g.checkStillLoggedOut
	if working {
		// Blocks only once the "continue" is sent, below.
		block = g.lockKeychain
	} else {
		block(t)
	}
	g.r.SetTurnError(queueLabel, claudeauth.AgentError{Key: "e1", Name: "authentication_error", Status: 401})
	r.die(g.r, queueLabel)
	rigs.WaitHolds(t, g.f, events.LoginHeld, 1)
	if working {
		succeedTest(g.ctx, t, g.f.H, g.fake)
		servertest.WaitState(t, rigs.DetectWait, "the resumed agent's continue", func() (bool, string) {
			got := g.starts() + " | " + strings.Join(g.r.Prompts(queueLabel), ",")
			return got == ",session-1 | continue", got
		})
		block(t)
	}

	g.f.H.RestartAfter(t, func() {
		if !g.f.H.Server.WaitSettled(10 * time.Second) {
			t.Fatal("the held run did not end with the server")
		}
		g.r.StopAll()
	})
	rigs.WaitLoginKnown(t, g.f.H)
	g.evs = g.f.Subscribe(g.ctx, t)
	block(t)
	select {
	case <-g.f.H.Server.StartupDone():
	case <-g.ctx.Done():
		t.Fatal("the start-up did not end")
	}
	return g
}

// Large: a restart that finds a held agent gone could resume it while the login is still blocked; only a real
// restart reclaims a hold with no session.
func TestClaudeLoginRestoredWorkingHoldOfAGoneAgentWaitsWhileBlocked(t *testing.T) {
	t.Parallel()
	for i, runner := range resumingRunners {
		t.Run(runner.name, func(t *testing.T) {
			t.Parallel()
			g := restartGone(t, i, true)

			servertest.WaitState(t, rigs.DetectWait, "a waiting hold, or a new agent", func() (bool, string) {
				run, _ := g.f.H.Server.Registry().Tracked(heldAddress)
				h := run.LoginHold
				return h != nil && !h.Working || g.starts() != ",session-1", fmt.Sprintf("hold %+v, starts %q", h, g.starts())
			})
			if got := g.starts(); got != ",session-1" {
				t.Fatalf("starts while blocked = %q, want no new agent", got)
			}

			g.unlock(t)
			servertest.WaitState(t, rigs.DetectWait, "the continue after unlock", func() (bool, string) {
				got := g.starts() + " | " + strings.Join(g.r.Prompts(queueLabel), ",")
				return got == ",session-1,session-2 | continue", got
			})
			servertest.CommitWork(t, g.turn(queueLabel), "01")
			rigs.ReportFinished(t, g.f, "01")
			g.completes(t, queueLabel)
		})
	}
}

// A budget kill and a process storm mark the run the same way.
// Large: a gx stop could miss a hold reclaimed for a gone agent, which then restarts on login success; only a
// real restart builds that hold.
func TestClaudeLoginRestoredHoldOfAGoneAgentEndsOnAStop(t *testing.T) {
	t.Parallel()
	for i, runner := range resumingRunners {
		for _, hold := range []string{"waiting", "working"} {
			t.Run(runner.name+"/"+hold, func(t *testing.T) {
				t.Parallel()
				g := restartGone(t, i, hold == "working")
				before := g.starts()
				servertest.WaitState(t, rigs.DetectWait, "the reclaimed hold", func() (bool, string) {
					run, ok := g.f.H.Server.Registry().Tracked(heldAddress)
					return run.LoginHold != nil && !run.LoginHold.Working, fmt.Sprintf("tracked %v, starts %q", ok, g.starts())
				})
				run, _ := g.f.H.Server.Registry().Tracked(heldAddress)

				if err := g.f.H.Server.Budget().Stopper().StormStop(run, procwatch.Storm{}); err != nil {
					t.Logf("stop: %v", err) // a gone session may refuse the stop
				}
				g.unlock(t)

				servertest.WaitState(t, rigs.DetectWait, "the end of the stopped run, or a new agent", func() (bool, string) {
					_, tracked := g.f.H.Server.Registry().Tracked(heldAddress)
					return !tracked || g.starts() != before, fmt.Sprintf("tracked %v, starts %q", tracked, g.starts())
				})
				if got := g.starts(); got != before {
					t.Fatalf("starts after the stop = %q, want %q", got, before)
				}
				if body := servertest.ReadFile(t, g.f.TicketFile(t, "01")); !strings.Contains(body, "status: paused") {
					t.Fatalf("stopped ticket is not paused:\n%s", body)
				}
			})
		}
	}
}

// unreachableFake counts the status calls an unreachable holder failed.
type unreachableFake struct {
	rigs.NamedFake
	failed *atomic.Int32
}

func (f unreachableFake) Status(s agentrunner.Session) (agentrunner.Status, error) {
	st, err := f.NamedFake.Status(s)
	if err != nil {
		f.failed.Add(1)
	}
	return st, err
}

// unreachablePromptFake counts the prompts an unreachable holder failed.
type unreachablePromptFake struct {
	rigs.NamedFake
	failed *atomic.Int32
}

func (f unreachablePromptFake) Prompt(s agentrunner.Session, text string) error {
	err := f.NamedFake.Prompt(s, text)
	if err != nil {
		f.failed.Add(1)
	}
	return err
}

// Large: a "continue" to an unreachable holder could end the hold or pause the ticket; only the real scheduler
// shows what it does with the failed send.
func TestClaudeLoginContinueWaitsOutAnUnreachableHolder(t *testing.T) {
	t.Parallel()
	var failed atomic.Int32
	g := startResumeRig(t, "pty", func(f rigs.NamedFake) agentrunner.Runner {
		return unreachablePromptFake{f, &failed}
	}, func(c *server.Config) { c.GuardPoll = 10 * time.Millisecond })
	g.checkStillLoggedOut(t)
	g.r.SetTurnError(queueLabel, claudeauth.AgentError{Key: "e1", Name: "authentication_error", Status: 401})
	g.r.SetState(queueLabel, agentrunner.StateIdle, "")
	rigs.WaitHolds(t, g.f, events.LoginHeld, 1)

	g.r.SetPromptErr(queueLabel, fmt.Errorf("prompt: %w", holder.ErrHolderUnreachable))
	succeedTest(g.ctx, t, g.f.H, g.fake)
	servertest.WaitState(t, rigs.DetectWait, "a failed continue", func() (bool, string) {
		return failed.Load() > 0, fmt.Sprintf("failed %d", failed.Load())
	})
	run, _ := g.f.H.Server.Registry().Tracked(heldAddress)
	if run.LoginHold == nil {
		t.Fatal("hold ended on the unreachable holder")
	}
	assertHeld(t, g.f.H, heldAddress, g.f.TicketFile(t, "01"), "authentication_error")

	g.r.SetPromptErr(queueLabel, nil)
	servertest.WaitState(t, rigs.DetectWait, "the continue", func() (bool, string) {
		got := strings.Join(g.r.Prompts(queueLabel), ",")
		return strings.HasSuffix(got, ",continue") && strings.Count(got, ",continue") == 1, got
	})
	servertest.CommitWork(t, g.turn(queueLabel), "01")
	rigs.ReportFinished(t, g.f, "01")
	g.completes(t, queueLabel)
}

// Large: the server's re-adopt cap could drop a waiting hold while its holder is unreachable; only the real
// guard loop keeps probing past that cap.
func TestClaudeLoginHoldWaitsOutAnUnreachableHolder(t *testing.T) {
	t.Parallel()
	for _, login := range []string{"stays blocked", "works meanwhile"} {
		t.Run(login, func(t *testing.T) {
			t.Parallel()
			var failed atomic.Int32
			g := startResumeRig(t, "pty", func(f rigs.NamedFake) agentrunner.Runner {
				return unreachableFake{f, &failed}
			}, func(c *server.Config) { c.GuardPoll = 10 * time.Millisecond })
			g.checkStillLoggedOut(t)
			g.r.SetTurnError(queueLabel, claudeauth.AgentError{Key: "e1", Name: "authentication_error", Status: 401})
			g.r.SetState(queueLabel, agentrunner.StateIdle, "")
			rigs.WaitHolds(t, g.f, events.LoginHeld, 1)

			g.r.SetCallErr(queueLabel, fmt.Errorf("status: %w", holder.ErrHolderUnreachable))
			if login == "works meanwhile" {
				succeedTest(g.ctx, t, g.f.H, g.fake)
			}
			held := func() bool {
				run, _ := g.f.H.Server.Registry().Tracked(heldAddress)
				return run.LoginHold != nil
			}
			// More failed calls than the re-adopt cap, so a dropped hold would show.
			servertest.WaitState(t, rigs.DetectWait, "failed status calls, or a dropped hold", func() (bool, string) {
				return failed.Load() > 20 || !held(), fmt.Sprintf("failed %d", failed.Load())
			})
			assertHeld(t, g.f.H, heldAddress, g.f.TicketFile(t, "01"), "authentication_error")

			g.r.SetCallErr(queueLabel, nil)
			if login == "stays blocked" {
				succeedTest(g.ctx, t, g.f.H, g.fake)
			}
			servertest.WaitState(t, rigs.DetectWait, "the continue", func() (bool, string) {
				got := strings.Join(g.r.Prompts(queueLabel), ",")
				return strings.HasSuffix(got, ",continue") && strings.Count(got, ",continue") == 1, got
			})
			servertest.CommitWork(t, g.turn(queueLabel), "01")
			rigs.ReportFinished(t, g.f, "01")
			g.completes(t, queueLabel)
		})
	}
}
