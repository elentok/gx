package loginflows_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/procwatch"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/testutil/claudefake"
)

// relaunches are the ways a live run asks for a new queue agent.
var relaunches = []struct {
	name, toStart string
	trigger       func(resumeRig)
	resumeID      string
	// heldLog is the run log while the relaunch waits.
	heldLog []string
}{
	{
		"dead holder", claudeauth.ToStartDeadHolder,
		func(g resumeRig) {
			g.r.SetCallErr(queueLabel, agentrunner.HolderDied("holder failed: dial"))
		},
		"session-1",
		[]string{string(events.LoginHeld)},
	},
	{
		// The turn ends with no report, and the stall nudge finds the pane hung.
		"hung pane", claudeauth.ToStartHungPane,
		func(g resumeRig) {
			g.r.FailNextPrompts(queueLabel, 1, &claudeui.HungPaneError{Screen: "> frozen"})
			g.r.Finish(queueLabel)
		},
		"",
		[]string{string(events.PromptNudged), string(events.LoginHeld)},
	},
}

// waitRelaunchHeld waits for the relaunch to wait for the login, off its slot.
func (g resumeRig) waitRelaunchHeld(t *testing.T, toStart string) {
	t.Helper()
	servertest.WaitState(t, rigs.DetectWait, "a held run with a released slot", func() (bool, string) {
		run, ok := g.f.H.Server.Registry().Tracked(heldAddress)
		h := run.LoginHold
		held := h != nil && h.ToStart == toStart && run.SlotReleased
		return held, fmt.Sprintf("tracked %v, hold %+v, released %v", ok, h, run.SlotReleased)
	})
}

// Large: a restart could drop a held relaunch or its released slot, or start the agent while blocked; only a
// real restart restores a wait with no turn.
func TestClaudeLoginRestartKeepsAHeldRelaunch(t *testing.T) {
	t.Parallel()
	for _, relaunch := range relaunches {
		t.Run(relaunch.name, func(t *testing.T) {
			t.Parallel()
			var cfg *server.Config
			g := startResumeRig(t, "pty", func(r rigs.NamedFake) agentrunner.Runner {
				return reattachFake{r, goneVerdicts["pty"]}
			}, quickSlotRelease, func(c *server.Config) {
				cfg = c
				c.StalledNudgeDelay = time.Millisecond
			})
			g.checkStillLoggedOut(t)
			relaunch.trigger(g)
			g.waitRelaunchHeld(t, relaunch.toStart)

			g.f.H.RestartAfter(t, func() {
				if !g.f.H.Server.WaitSettled(10 * time.Second) {
					t.Fatal("the held run did not end with the server")
				}
				// A dead holder's agent is gone; a hung pane lives on.
				if relaunch.toStart == claudeauth.ToStartDeadHolder {
					g.r.StopAll()
				}
				// No new release can happen, so a released slot was a saved one.
				cfg.WaitingSlotGrace = time.Hour
			})
			rigs.WaitLoginKnown(t, g.f.H)
			g.evs = g.f.Subscribe(g.ctx, t)
			g.checkStillLoggedOut(t)
			select {
			case <-g.f.H.Server.StartupDone():
			case <-g.ctx.Done():
				t.Fatal("the start-up did not end")
			}

			g.waitRelaunchHeld(t, relaunch.toStart)
			if ids := g.r.ResumeIDs(queueLabel); len(ids) != 1 {
				t.Fatalf("starts while blocked = %q, want only the first", ids)
			}

			g.relaunchesAfterRelease(t, relaunch.resumeID, relaunch.heldLog)
		})
	}
}

// relaunchesAfterRelease releases the login and sees the one relaunched agent
// start, finish and merge.
func (g resumeRig) relaunchesAfterRelease(t *testing.T, resumeID string, heldLog []string) {
	t.Helper()
	g.fake.Update(func(s *claudefake.State) { s.KeychainExit = 0 })
	succeedTest(g.ctx, t, g.f.H, g.fake)

	want := []string{"", resumeID}
	servertest.WaitState(t, rigs.DetectWait, "the relaunched agent's prompt", func() (bool, string) {
		ids, prompts := g.r.ResumeIDs(queueLabel), g.r.Prompts(queueLabel)
		return slices.Equal(ids, want) && len(prompts) == 1, fmt.Sprintf("%q, %q", ids, prompts)
	})
	// A relaunch gets the ticket's prompt; "continue" is for a held turn.
	if got := g.r.Prompts(queueLabel)[0]; got == "continue" {
		t.Fatalf("relaunch prompt = %q, want the launch prompt", got)
	}
	servertest.CommitWork(t, g.turn(queueLabel), "01")
	rigs.ReportFinished(t, g.f, "01")
	g.completes(t, queueLabel)
	wantLog := append(slices.Clone(heldLog), string(events.Resumed))
	if got := loginEvents(t, g.f.H, servertest.SchedEpic); !slices.Equal(got, wantLog) {
		t.Fatalf("run log = %v, want %v", got, wantLog)
	}
}

// A budget kill and a process storm mark the run the same way.
// Large: a gx stop could miss a held relaunch, which then starts an agent on login success; only the real
// scheduler's stop reaches a run waiting to relaunch.
func TestClaudeLoginHeldRelaunchStoppedByGxStartsNoAgent(t *testing.T) {
	t.Parallel()
	for _, relaunch := range relaunches {
		for _, login := range []string{"works at once", "stays blocked"} {
			t.Run(relaunch.name+"/"+login, func(t *testing.T) {
				t.Parallel()
				g := startResumeRig(t, "pty", nil, quickSlotRelease,
					func(c *server.Config) { c.StalledNudgeDelay = time.Millisecond })
				g.checkStillLoggedOut(t)
				relaunch.trigger(g)
				g.waitRelaunchHeld(t, relaunch.toStart)
				run, _ := g.f.H.Server.Registry().Tracked(heldAddress)

				if err := g.f.H.Server.Budget().Stopper().StormStop(run, procwatch.Storm{}); err != nil {
					t.Logf("stop: %v", err) // a dead holder's session may refuse the stop
				}
				if login == "works at once" {
					succeedTest(g.ctx, t, g.f.H, g.fake)
				}

				servertest.WaitState(t, rigs.DetectWait, "the end of the stopped run, or a new agent", func() (bool, string) {
					_, tracked := g.f.H.Server.Registry().Tracked(heldAddress)
					ids := g.r.ResumeIDs(queueLabel)
					return !tracked || len(ids) > 1, fmt.Sprintf("tracked %v, starts %q", tracked, ids)
				})
				if ids := g.r.ResumeIDs(queueLabel); len(ids) != 1 {
					t.Fatalf("starts after the stop = %q, want only the first", ids)
				}
			})
		}
	}
}

// Large: the server could relaunch a dead or hung agent while the login is blocked; only the real scheduler's
// relaunch path makes that start.
func TestClaudeLoginBlockedRelaunchesNoQueueAgent(t *testing.T) {
	t.Parallel()
	for _, relaunch := range relaunches {
		for _, login := range startBlocks {
			t.Run(relaunch.name+"/"+login.name, func(t *testing.T) {
				t.Parallel()
				g := startResumeRig(t, "pty", nil, quickSlotRelease,
					func(c *server.Config) { c.StalledNudgeDelay = time.Millisecond })
				login.block(g, t)

				relaunch.trigger(g)

				g.waitRelaunchHeld(t, relaunch.toStart)
				if got := loginEvents(t, g.f.H, servertest.SchedEpic); !slices.Equal(got, relaunch.heldLog) {
					t.Fatalf("run log = %v, want %v", got, relaunch.heldLog)
				}
				if ids := g.r.ResumeIDs(queueLabel); len(ids) != 1 {
					t.Fatalf("starts while blocked = %q, want only the first", ids)
				}

				g.relaunchesAfterRelease(t, relaunch.resumeID, relaunch.heldLog)
			})
		}
	}
}
