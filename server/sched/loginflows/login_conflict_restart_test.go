package loginflows_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/testutil/claudefake"
)

// Large: a restart or crash could abort a held resolver's cherry-pick or start a second agent; only a real
// restart reclaims it past an orphaned merge lock.
func TestClaudeLoginRestartKeepsAHeldMergeConflictAgent(t *testing.T) {
	t.Parallel()
	for _, runner := range resumingRunners {
		// A crash, unlike a stop, leaves the merge lock behind.
		for _, agent := range []string{"live", "dead", "dead after a crash"} {
			t.Run(runner.name+"/"+agent, func(t *testing.T) {
				t.Parallel()
				dead, crashed := agent != "live", agent == "dead after a crash"
				g := startResumeRig(t, runner.name, func(r rigs.NamedFake) agentrunner.Runner {
					return reattachFake{r, goneVerdicts[runner.name]}
				})
				g.clash(t)
				first := g.r.Prompts(resolverLabel)[0]
				g.r.SetTurnError(resolverLabel, claudeauth.AgentError{Key: "e1", Name: "authentication_error", Status: 401})
				if dead {
					runner.die(g.r, resolverLabel)
				} else {
					g.r.SetState(resolverLabel, agentrunner.StateIdle, "")
				}
				rigs.WaitHolds(t, g.f, events.LoginHeld, 1)
				failThenKeepHeld(g.ctx, t, g.f.H, g.fake, claudefake.APILoggedOut, claudelogin.StateLoggedOut)

				g.f.H.RestartAfter(t, func() {
					// The old hold must end first, else it sees the dropped session.
					if !g.f.H.Server.WaitSettled(10 * time.Second) {
						t.Fatal("the held run did not end with the server")
					}
					if dead {
						g.r.StopAll()
					}
					if crashed {
						rigs.OrphanMergeLock(t, g.f.H, servertest.SchedEpic)
					}
				})
				rigs.WaitLoginKnown(t, g.f.H)
				g.evs = g.f.Subscribe(g.ctx, t)
				g.checkStillLoggedOut(t)

				// The server recovers merges and reclaims after it starts to answer.
				select {
				case <-g.f.H.Server.StartupDone():
				case <-g.ctx.Done():
					t.Fatal("the start-up did not end")
				}
				servertest.GitOut(t, g.f.FeatureWorktree(t), "rev-parse", "-q", "--verify", "CHERRY_PICK_HEAD")
				if body := servertest.ReadFile(t, g.f.TicketFile(t, "01a")); !strings.Contains(body, "status: claimed") {
					t.Fatalf("the held conflict ticket is not claimed:\n%s", body)
				}
				servertest.WaitState(t, rigs.DetectWait, "the reclaimed hold", func() (bool, string) {
					run, ok := g.f.H.Server.Registry().Tracked(heldAddress)
					return run.LoginHold != nil, fmt.Sprintf("tracked %v, hold %+v", ok, run.LoginHold)
				})
				if got := g.r.ResumeIDs(resolverLabel); len(got) != 1 {
					t.Fatalf("starts while logged out = %q, want only the first", got)
				}

				succeedTest(g.ctx, t, g.f.H, g.fake)

				// A live agent is prompted in place, a dead one is resumed.
				want := " | " + first + ",continue"
				if dead {
					want = ",session-2 | continue"
				}
				sends := func() string {
					return strings.Join(g.r.ResumeIDs(resolverLabel), ",") + " | " + strings.Join(g.r.Prompts(resolverLabel), ",")
				}
				servertest.WaitState(t, rigs.DetectWait, "the sends "+want, func() (bool, string) {
					got := sends()
					return got == want, got
				})

				rigs.ResolveClash(t, g.turn(resolverLabel))
				g.completes(t, resolverLabel)
				if got := sends(); got != want {
					t.Fatalf("sends = %q, want %q", got, want)
				}
				wantLog := []string{string(events.LoginHeld), string(events.Resumed)}
				if got := loginEvents(t, g.f.H, servertest.SchedEpic); !slices.Equal(got, wantLog) {
					t.Fatalf("run log = %v, want %v", got, wantLog)
				}
			})
		}
	}
}
