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

func TestClaudeLoginBlockedRelaunchesNoQueueAgent(t *testing.T) {
	t.Parallel()
	blocks := []struct {
		name  string
		block func(resumeRig, *testing.T)
	}{{"logged out", resumeRig.checkStillLoggedOut}, {"locked", resumeRig.lockKeychain}}
	for _, relaunch := range relaunches {
		for _, login := range blocks {
			t.Run(relaunch.name+"/"+login.name, func(t *testing.T) {
				t.Parallel()
				g := startResumeRig(t, "pty", nil, quickSlotRelease,
					func(c *server.Config) { c.StalledNudgeDelay = time.Millisecond })
				login.block(g, t)

				relaunch.trigger(g)

				servertest.WaitState(t, rigs.DetectWait, "a held run with a released slot", func() (bool, string) {
					run, ok := g.f.H.Server.Registry().Tracked(heldAddress)
					h := run.LoginHold
					held := h != nil && h.ToStart == relaunch.toStart && run.SlotReleased
					return held, fmt.Sprintf("tracked %v, hold %+v, released %v", ok, h, run.SlotReleased)
				})
				if got := loginEvents(t, g.f.H, servertest.SchedEpic); !slices.Equal(got, relaunch.heldLog) {
					t.Fatalf("run log = %v, want %v", got, relaunch.heldLog)
				}
				if ids := g.r.ResumeIDs(queueLabel); len(ids) != 1 {
					t.Fatalf("starts while blocked = %q, want only the first", ids)
				}

				g.fake.Update(func(s *claudefake.State) { s.KeychainExit = 0 })
				succeedTest(g.ctx, t, g.f.H, g.fake)

				want := []string{"", relaunch.resumeID}
				servertest.WaitState(t, rigs.DetectWait, "the relaunched agent's prompt", func() (bool, string) {
					ids := g.r.ResumeIDs(queueLabel)
					return slices.Equal(ids, want) && len(g.r.Prompts(queueLabel)) == 1, ""
				})
				servertest.CommitWork(t, g.turn(queueLabel), "01")
				rigs.ReportFinished(t, g.f, "01")
				g.completes(t, queueLabel)
				wantLog := append(slices.Clone(relaunch.heldLog), string(events.Resumed))
				if got := loginEvents(t, g.f.H, servertest.SchedEpic); !slices.Equal(got, wantLog) {
					t.Fatalf("run log = %v, want %v", got, wantLog)
				}
			})
		}
	}
}
