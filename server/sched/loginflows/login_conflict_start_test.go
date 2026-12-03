package loginflows_test

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/events"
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

func TestClaudeLoginRestartKeepsTheWaitToStartAMergeConflictAgent(t *testing.T) {
	t.Parallel()
	for _, runner := range resumingRunners {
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
