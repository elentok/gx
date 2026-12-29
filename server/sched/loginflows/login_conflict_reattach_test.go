package loginflows_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/testutil/claudefake"
)

// Large: a resolver turn that ended on the error while gx was down could be merged, aborted or paused; only a
// real restart over an orphaned merge lock reads it.
func TestClaudeLoginRestartAfterAMergeConflictTurnEndedOnTheLoginError(t *testing.T) {
	t.Parallel()
	for _, runner := range resumingRunners {
		t.Run(runner.name, func(t *testing.T) {
			t.Parallel()
			headless := runner.name == "headless"
			var cfg *server.Config
			var cut atomic.Bool
			end := make(chan struct{})
			var restarted reattachFake
			g := startResumeRig(t, runner.name, func(r rigs.NamedFake) agentrunner.Runner {
				restarted = reattachFake{r, goneVerdicts[runner.name]}
				return cutOffWait{restarted, &cut, end}
			}, func(c *server.Config) {
				cfg = c
				// The cut-off merge never ends, so the stop must not wait it out.
				c.MergeStopTimeout = 100 * time.Millisecond
			})
			t.Cleanup(func() { close(end) })
			g.clash(t)
			first := g.r.Prompts(resolverLabel)[0]

			g.f.H.RestartAfter(t, func() {
				cut.Store(true)
				g.r.SetTurnError(resolverLabel, claudeauth.AgentError{Key: "e1", Name: "authentication_error", Status: 401})
				if headless {
					g.r.Finish(resolverLabel)
				} else {
					g.r.SetState(resolverLabel, agentrunner.StateIdle, "")
				}
				// The cut-off merge of the first server never lets go of it.
				rigs.OrphanMergeLock(t, g.f.H, servertest.SchedEpic)
				servertest.WithRunner(restarted)(cfg)
			})
			rigs.WaitLoginKnown(t, g.f.H)
			g.evs = g.f.Subscribe(g.ctx, t)

			project := filepath.Join(g.f.H.TicketStore, "proj")
			servertest.WaitState(t, rigs.DetectWait, "a hold or a pause", func() (bool, string) {
				run, _ := g.f.H.Server.Registry().Tracked(heldAddress)
				_, parent := runlog.LatestPauseEvent(project, servertest.SchedEpic, "01")
				_, child := runlog.LatestPauseEvent(project, servertest.SchedEpic, "01a")
				return run.LoginHold != nil || parent || child, fmt.Sprintf("hold %+v", run.LoginHold)
			})
			assertHeld(t, g.f.H, heldAddress, g.f.TicketFile(t, "01"), "authentication_error")
			// The pick is still open: nothing was merged or aborted.
			servertest.GitOut(t, g.f.FeatureWorktree(t), "rev-parse", "-q", "--verify", "CHERRY_PICK_HEAD")

			failThenKeepHeld(g.ctx, t, g.f.H, g.fake, claudefake.APILoggedOut, claudelogin.StateLoggedOut)
			succeedTest(g.ctx, t, g.f.H, g.fake)
			// An idle agent is prompted in place, a done one is resumed.
			want := " | " + first + ",continue"
			if headless {
				want = ",session-2 | continue"
			}
			servertest.WaitState(t, rigs.DetectWait, "the sends "+want, func() (bool, string) {
				got := strings.Join(g.r.ResumeIDs(resolverLabel), ",") + " | " + strings.Join(g.r.Prompts(resolverLabel), ",")
				return got == want, got
			})
			rigs.ResolveClash(t, g.turn(resolverLabel))
			g.completes(t, resolverLabel)
		})
	}
}

// Large: a reclaimed resolver out of retries could stay running or unpaused, or Retry could reuse its stale
// child; only a real restart reclaims the hold.
func TestClaudeLoginRestartStopsAHeldMergeConflictAgentThatRunsOutOfRetries(t *testing.T) {
	t.Parallel()
	g := startResumeRig(t, "pty", func(r rigs.NamedFake) agentrunner.Runner {
		return reattachFake{r, goneVerdicts["pty"]}
	}, func(c *server.Config) {
		c.ClaudeLogin.RetryDelays = []time.Duration{time.Millisecond, 2 * time.Millisecond, 4 * time.Millisecond}
	})
	g.clash(t)
	errors := 0
	fail := func() {
		errors++
		g.r.SetTurnError(resolverLabel, claudeauth.AgentError{Key: fmt.Sprint("e", errors), Name: "authentication_error", Status: 401})
		g.r.SetState(resolverLabel, agentrunner.StateIdle, "")
	}
	fail()
	failThenKeepHeld(g.ctx, t, g.f.H, g.fake, claudefake.APILoggedOut, claudelogin.StateLoggedOut)

	g.f.H.RestartAfter(t, func() {
		// The old hold must end first, else it sees what follows.
		if !g.f.H.Server.WaitSettled(10 * time.Second) {
			t.Fatal("the held run did not end with the server")
		}
	})
	rigs.WaitLoginKnown(t, g.f.H)
	g.evs = g.f.Subscribe(g.ctx, t)
	g.checkStillLoggedOut(t)
	succeedTest(g.ctx, t, g.f.H, g.fake)

	project := filepath.Join(g.f.H.TicketStore, "proj")
	prompts := 1
	servertest.WaitState(t, rigs.DetectWait, "the retries pause", func() (bool, string) {
		if n := len(g.r.Prompts(resolverLabel)); n > prompts {
			prompts = n
			fail()
		}
		pause, ok := runlog.LatestPauseEvent(project, servertest.SchedEpic, "01")
		_, tracked := g.f.H.Server.Registry().Tracked(heldAddress)
		return ok && pause.Reason == retriesSpentText && !tracked, fmt.Sprintf("prompts %d, pause %q", prompts, pause.Reason)
	})
	if _, found, err := g.r.Find(resolverLabel); err != nil || found {
		t.Fatalf("conflict agent found = %v (%v), want it stopped", found, err)
	}

	if res, err := g.f.H.Client.Tickets.Retry(g.ctx, heldAddress, false); err != nil || res.Refused {
		t.Fatalf("retry: %+v, %v", res, err)
	}
	g.r.SetTurnError(resolverLabel, claudeauth.AgentError{})
	// Retry starts the ticket's agent again, and its finish merges again.
	g.waitStarts(t, queueLabel, 2)
	g.waitPrompted(t, queueLabel)
	rigs.ReportFinished(t, g.f, "01")
	g.r.Finish(queueLabel)
	// gx cancels the stale child, so the new agent works on a new one.
	const next = "conflict-01b"
	g.waitPrompted(t, next)
	rigs.ResolveClash(t, g.turn(next))
	g.r.Finish(next)
	// The branch is deleted last by a merge.
	servertest.WaitState(t, rigs.DetectWait, "01 to be merged", func() (bool, string) {
		branches := g.f.Git(t, "branch", "--list", "ralph-loop/*")
		return strings.TrimSpace(branches) == "", branches
	})
	g.f.AssertMerged(t, "01")
}
