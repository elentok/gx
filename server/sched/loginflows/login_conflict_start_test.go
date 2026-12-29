package loginflows_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/procwatch"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/testutil/claudefake"
	"github.com/elentok/gx/testutil/runnerfake"
)

// clashWhileBlocked has the queue agent finish into a merge conflict once the
// login blocks, and waits for the hold.
func (g resumeRig) clashWhileBlocked(t *testing.T, block func(*testing.T)) {
	t.Helper()
	block(t)
	rigs.CommitAndClash(t, g.f, g.turn(queueLabel))
	rigs.ReportFinished(t, g.f, "01")
	g.r.Finish(queueLabel)
	rigs.WaitHolds(t, g.f, events.LoginHeld, 1)
}

// lockKeychain has the login tested and found locked.
func (g resumeRig) lockKeychain(t *testing.T) {
	t.Helper()
	g.fake.Update(func(s *claudefake.State) { s.KeychainExit, s.API = 36, claudefake.APIOK })
	servertest.WaitState(t, rigs.DetectWait, "a locked keychain", func() (bool, string) {
		_, err := g.f.H.Server.ClaudeLogin().CheckAgain(g.ctx)
		state := g.f.H.Server.ClaudeLogin().Status().State
		return state == claudelogin.StateLocked, fmt.Sprintf("%s, %v", state, err)
	})
}

// assertWaitingToStart checks the merge-conflict agent is held before its start.
func (g resumeRig) assertWaitingToStart(t *testing.T) {
	t.Helper()
	servertest.WaitState(t, rigs.DetectWait, "a held run with a released slot", func() (bool, string) {
		run, ok := g.f.H.Server.Registry().Tracked(heldAddress)
		h := run.LoginHold
		held := h != nil && h.ToStart == claudeauth.ToStartConflict && !h.Working && run.SlotReleased
		return held, fmt.Sprintf("tracked %v, hold %+v, released %v", ok, h, run.SlotReleased)
	})
	assertHeld(t, g.f.H, heldAddress, g.f.TicketFile(t, "01"), "")
	if ids := g.r.ResumeIDs(resolverLabel); len(ids) != 0 {
		t.Fatalf("conflict agent starts while blocked = %q, want none", ids)
	}
}

// resolvesAfterRelease releases the login and sees the one merge-conflict agent
// start, resolve and merge.
func (g resumeRig) resolvesAfterRelease(t *testing.T) {
	t.Helper()
	g.fake.Update(func(s *claudefake.State) { s.KeychainExit = 0 })
	succeedTest(g.ctx, t, g.f.H, g.fake)
	g.waitPrompted(t, resolverLabel)
	rigs.ResolveClash(t, g.turn(resolverLabel))
	g.completes(t, resolverLabel)
	if ids := g.r.ResumeIDs(resolverLabel); !slices.Equal(ids, []string{""}) {
		t.Fatalf("conflict agent starts = %q, want one fresh start", ids)
	}
	want := []string{string(events.LoginHeld), string(events.Resumed)}
	if got := loginEvents(t, g.f.H, servertest.SchedEpic); !slices.Equal(got, want) {
		t.Fatalf("run log = %v, want %v", got, want)
	}
}

func quickSlotRelease(c *server.Config) {
	c.WaitingSlotGrace, c.MaxReleasedAgents = time.Millisecond, 1
}

// Large: a blocked login could still start the resolver, or start it twice on release; only a real git conflict
// and the scheduler's slot release reach that wait.
func TestClaudeLoginBlockedStartsNoMergeConflictAgent(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		block func(resumeRig, *testing.T)
	}{
		{"logged out", resumeRig.checkStillLoggedOut},
		{"locked", resumeRig.lockKeychain},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			g := startResumeRig(t, "pty", nil, quickSlotRelease)
			g.clashWhileBlocked(t, func(t *testing.T) { tc.block(g, t) })

			g.assertWaitingToStart(t)

			g.resolvesAfterRelease(t)
		})
	}
}

// A gx stop or a cancel ends the wait to start the merge-conflict agent.
// Large: a stop or cancel could leave the cherry-pick open, or let the resolver start later; only the real
// scheduler's stop against real git shows it.
func TestClaudeLoginStoppedWaitStartsNoMergeConflictAgent(t *testing.T) {
	t.Parallel()
	for _, end := range []string{"gx stop", "cancel"} {
		for _, login := range []string{"works at once", "stays blocked"} {
			t.Run(end+"/"+login, func(t *testing.T) {
				t.Parallel()
				g := startResumeRig(t, "pty", nil, quickSlotRelease)
				g.clashWhileBlocked(t, g.checkStillLoggedOut)
				g.assertWaitingToStart(t)
				run, _ := g.f.H.Server.Registry().Tracked(heldAddress)

				if end == "gx stop" {
					if err := g.f.H.Server.Budget().Stopper().StormStop(run, procwatch.Storm{}); err != nil {
						t.Logf("stop: %v", err)
					}
				} else if res, err := g.f.H.Client.Tickets.Cancel(g.ctx, heldAddress, true); err != nil || res.Refused {
					t.Fatalf("cancel = %+v, %v", res, err)
				}
				if login == "works at once" {
					succeedTest(g.ctx, t, g.f.H, g.fake)
				}

				servertest.WaitState(t, rigs.DetectWait, "the end of the stopped run, or a new agent", func() (bool, string) {
					_, tracked := g.f.H.Server.Registry().Tracked(heldAddress)
					ids := g.r.ResumeIDs(resolverLabel)
					return !tracked || len(ids) > 0, fmt.Sprintf("tracked %v, starts %q", tracked, ids)
				})
				if ids := g.r.ResumeIDs(resolverLabel); len(ids) != 0 {
					t.Fatalf("conflict agent starts after the %s = %q, want none", end, ids)
				}
				pick := exec.Command("git", "rev-parse", "-q", "--verify", "CHERRY_PICK_HEAD")
				pick.Dir = g.f.FeatureWorktree(t)
				if err := pick.Run(); err == nil {
					t.Fatal("a cherry-pick is still in progress after the " + end)
				}
				body := servertest.ReadFile(t, g.f.TicketFile(t, "01"))
				if end == "cancel" {
					if !strings.Contains(body, "status: cancelled") {
						t.Fatalf("cancelled ticket is not cancelled:\n%s", body)
					}
				} else if !strings.Contains(body, "status: paused") || strings.Contains(body, "iteration-error") {
					t.Fatalf("stopped ticket is not paused by the stop:\n%s", body)
				}
			})
		}
	}
}

// Large: Retry after a stopped wait could reuse the old conflict child and never merge; only a second real
// merge, over what the stop left, shows it.
func TestClaudeLoginRetryAfterAStoppedWaitMergesWithANewConflictAgent(t *testing.T) {
	t.Parallel()
	g := startResumeRig(t, "pty", nil, quickSlotRelease)
	g.clashWhileBlocked(t, g.checkStillLoggedOut)
	g.assertWaitingToStart(t)
	run, _ := g.f.H.Server.Registry().Tracked(heldAddress)
	if err := g.f.H.Server.Budget().Stopper().StormStop(run, procwatch.Storm{}); err != nil {
		t.Logf("stop: %v", err)
	}
	servertest.WaitState(t, rigs.DetectWait, "the end of the stopped run", func() (bool, string) {
		_, tracked := g.f.H.Server.Registry().Tracked(heldAddress)
		return !tracked, fmt.Sprintf("tracked %v", tracked)
	})
	g.fake.Update(func(s *claudefake.State) { s.KeychainExit = 0 })
	succeedTest(g.ctx, t, g.f.H, g.fake)

	if res, err := g.f.H.Client.Tickets.Retry(g.ctx, heldAddress, false); err != nil || res.Refused {
		t.Fatalf("retry = %+v, %v", res, err)
	}

	// The retry runs the ticket again; its work still conflicts with trunk.
	servertest.WaitState(t, rigs.DetectWait, "the queue agent's second start", func() (bool, string) {
		cwds := g.r.StartCwds(queueLabel)
		return len(cwds) == 2, fmt.Sprintf("%q", cwds)
	})
	// The first conflict child kept its ticket, so the retry's is a new one.
	const retried = "conflict-01b"
	rigs.ReportFinished(t, g.f, "01")
	g.r.Finish(queueLabel)
	g.waitPrompted(t, retried)
	rigs.ResolveClash(t, g.turn(retried))
	g.completes(t, retried)
	if ids := g.r.ResumeIDs(retried); !slices.Equal(ids, []string{""}) {
		t.Fatalf("new conflict agent starts = %q, want one fresh start", ids)
	}
	if ids := g.r.ResumeIDs(resolverLabel); len(ids) != 0 {
		t.Fatalf("stopped conflict agent starts = %q, want none", ids)
	}
}

// Large: a restart or crash could abort the cherry-pick, unclaim the child or start the resolver while blocked;
// only a real restart over real git shows it.
func TestClaudeLoginRestartKeepsTheWaitToStartAMergeConflictAgent(t *testing.T) {
	t.Parallel()
	// No conflict agent exists yet in this wait, so the runner changes nothing.
	for _, runner := range resumingRunners[:1] {
		// A crash, unlike a stop, leaves the merge lock behind.
		for _, end := range []string{"stop", "crash"} {
			t.Run(runner.name+"/"+end, func(t *testing.T) {
				t.Parallel()
				g := startResumeRig(t, runner.name, func(r rigs.NamedFake) agentrunner.Runner {
					return reattachFake{r, goneVerdicts[runner.name]}
				}, quickSlotRelease)
				g.clashWhileBlocked(t, g.checkStillLoggedOut)
				g.assertWaitingToStart(t)

				g.f.H.RestartAfter(t, func() {
					if !g.f.H.Server.WaitSettled(10 * time.Second) {
						t.Fatal("the held run did not end with the server")
					}
					if end == "crash" {
						rigs.OrphanMergeLock(t, g.f.H, servertest.SchedEpic)
					}
				})
				rigs.WaitLoginKnown(t, g.f.H)
				g.evs = g.f.Subscribe(g.ctx, t)
				g.checkStillLoggedOut(t)
				select {
				case <-g.f.H.Server.StartupDone():
				case <-g.ctx.Done():
					t.Fatal("the start-up did not end")
				}

				g.assertWaitingToStart(t)
				servertest.GitOut(t, g.f.FeatureWorktree(t), "rev-parse", "-q", "--verify", "CHERRY_PICK_HEAD")
				if body := servertest.ReadFile(t, g.f.TicketFile(t, "01a")); !strings.Contains(body, "status: claimed") {
					t.Fatalf("the conflict ticket is not claimed:\n%s", body)
				}

				g.resolvesAfterRelease(t)
			})
		}
	}
}

// Large: a wait restored after a restart could ignore a gx stop and start the resolver on release; only a
// restart builds the restored wait.
func TestClaudeLoginRestoredWaitToStartAMergeConflictAgentEndsOnAGxStop(t *testing.T) {
	t.Parallel()
	for _, runner := range resumingRunners[:1] {
		t.Run(runner.name, func(t *testing.T) {
			t.Parallel()
			g := startResumeRig(t, runner.name, func(r rigs.NamedFake) agentrunner.Runner {
				return reattachFake{r, goneVerdicts[runner.name]}
			}, quickSlotRelease)
			g.clashWhileBlocked(t, g.checkStillLoggedOut)
			g.assertWaitingToStart(t)
			g.f.H.RestartAfter(t, func() {
				if !g.f.H.Server.WaitSettled(10 * time.Second) {
					t.Fatal("the held run did not end with the server")
				}
			})
			rigs.WaitLoginKnown(t, g.f.H)
			g.checkStillLoggedOut(t)
			select {
			case <-g.f.H.Server.StartupDone():
			case <-g.ctx.Done():
				t.Fatal("the start-up did not end")
			}
			g.assertWaitingToStart(t)
			run, _ := g.f.H.Server.Registry().Tracked(heldAddress)

			if err := g.f.H.Server.Budget().Stopper().StormStop(run, procwatch.Storm{}); err != nil {
				t.Logf("stop: %v", err)
			}
			succeedTest(g.ctx, t, g.f.H, g.fake)

			servertest.WaitState(t, rigs.DetectWait, "the end of the stopped run, or a new agent", func() (bool, string) {
				_, tracked := g.f.H.Server.Registry().Tracked(heldAddress)
				ids := g.r.ResumeIDs(resolverLabel)
				return !tracked || len(ids) > 0, fmt.Sprintf("tracked %v, starts %q", tracked, ids)
			})
			if ids := g.r.ResumeIDs(resolverLabel); len(ids) != 0 {
				t.Fatalf("conflict agent starts after the stop = %q, want none", ids)
			}
		})
	}
}

// Large: a blocked Claude login could hold a Codex ticket's resolver; only a real conflict shows which agent
// kind the merge path gives it.
func TestClaudeLoginBlockedStartsACodexMergeConflictAgent(t *testing.T) {
	t.Parallel()
	g := resumeRig{r: rigs.NewNamedFake(runnerfake.NewRunner(), "pty"), fake: claudefake.New(t)}
	// Without the fake on PATH the launch finds the machine's own codex.
	codexOnPath := servertest.WithEnv("PATH=" + servertest.FakeCodexDir(t) + string(os.PathListSeparator) + os.Getenv("PATH"))
	g.f = servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}}, nil,
		rigs.WatchLogin(g.fake), servertest.WithRunner(g.r), codexOnPath)
	t.Cleanup(g.r.StopAll)
	rigs.WaitLoginKnown(t, g.f.H)
	ctx, cancel := context.WithTimeout(context.Background(), rigs.DetectWait)
	t.Cleanup(cancel)
	g.ctx = ctx
	g.checkStillLoggedOut(t)
	g.evs = g.f.Subscribe(ctx, t)
	if res, err := g.f.H.Client.Queue.Add(ctx, heldAddress, "codex"); err != nil || res.Refused {
		t.Fatalf("queue add = %+v, %v", res, err)
	}
	g.waitPrompted(t, queueLabel)

	g.clash(t)

	rigs.ResolveClash(t, g.turn(resolverLabel))
	g.completes(t, resolverLabel)
	if got := loginEvents(t, g.f.H, servertest.SchedEpic); len(got) != 0 {
		t.Fatalf("run log = %v, want no Login hold", got)
	}
}
