package loginflows_test

import (
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/recovery"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/claudefake"
	"github.com/elentok/gx/tickets/schema"
)

// startBlocks are the ways the login blocks a start, with the verdict a held
// ticket explains itself by.
var startBlocks = []struct {
	name, verdict string
	block         func(resumeRig, *testing.T)
}{
	{"logged out", wire.VerdictClaudeLoggedOut, resumeRig.checkStillLoggedOut},
	{"locked", wire.VerdictClaudeKeychainLocked, resumeRig.lockKeychain},
}

func (g resumeRig) release(t *testing.T) {
	t.Helper()
	g.fake.Update(func(s *claudefake.State) { s.KeychainExit = 0 })
	succeedTest(g.ctx, t, g.f.H, g.fake)
}

// assertClaimHeld waits for address to explain the login hold, then checks
// label has had no start beyond the first starts ones.
func (g resumeRig) assertClaimHeld(t *testing.T, address, verdict, label string, starts int) {
	t.Helper()
	started := func() bool { return len(g.r.ResumeIDs(label)) > starts }
	// A start ends the wait too, so that a missing hold fails as one.
	servertest.WaitState(t, rigs.DetectWait, address+" explains "+verdict, func() (bool, string) {
		ex, err := g.f.H.Client.Reads.Explain(g.ctx, address)
		return started() || err == nil && ex.Verdict == verdict, fmt.Sprintf("%s %s, %v", ex.Verdict, ex.Reason, err)
	})
	// negative wait: a claim would show within a few ticks
	if servertest.Poll(300*time.Millisecond, started) {
		t.Fatalf("%s started during a blocked login: %q", label, g.r.ResumeIDs(label))
	}
}

func (g resumeRig) waitStarts(t *testing.T, label string, starts int) {
	t.Helper()
	servertest.WaitState(t, rigs.DetectWait, label+" starts", func() (bool, string) {
		ids := g.r.ResumeIDs(label)
		return len(ids) == starts, fmt.Sprintf("%q", ids)
	})
}

// pauseGone pauses the running ticket and waits for its run to end, since a
// relaunch is refused while the run is tracked.
func (g resumeRig) pauseGone(t *testing.T) {
	t.Helper()
	if err := g.f.H.Server.PauseAs(heldAddress, events.IterationError, "boom"); err != nil {
		t.Fatalf("pause: %v", err)
	}
	g.r.StopAll()
	servertest.WaitFor(t, rigs.DetectWait, "the end of the paused run", func() bool {
		_, tracked := g.f.H.Server.Registry().Tracked(heldAddress)
		return !tracked
	})
}

// loggedOutOnly is the only block of the claim-hold tests below: the locked keychain blocks a start
// through the same claim hold, and TestClaudeLoginHoldsClaudeClaimsUntilItWorks/keychain_locked
// releases it. Tests of other paths, such as a relaunch, loop over startBlocks.
var loggedOutOnly = slices.DeleteFunc(slices.Clone(startBlocks), func(b struct {
	name, verdict string
	block         func(resumeRig, *testing.T)
}) bool {
	return b.verdict != wire.VerdictClaudeLoggedOut
})

// Large: answering a question could start the agent at once, past the blocked login; only a running server goes
// from the answer through the claim hold.
func TestClaudeLoginBlockedStartsNoAgentForAnAnsweredRestart(t *testing.T) {
	t.Parallel()
	for _, login := range loggedOutOnly {
		t.Run(login.name, func(t *testing.T) {
			t.Parallel()
			g := startResumeRig(t, "pty", nil)
			login.block(g, t)
			body := "## Question\n\nKeep it?\n\n```gx-question\n" + servertest.OptionsBlock +
				"```\n\n## Handoff\n\nHalf done.\n"
			if res, err := g.f.H.Client.Tickets.Ask(g.ctx, heldAddress, body); err != nil || res.Refused {
				t.Fatalf("ask = %+v, %v", res, err)
			}
			g.r.Finish(queueLabel)
			// An answer before the run waits races the end of its turn.
			servertest.WaitFor(t, rigs.DetectWait, "a run waiting on the answer", func() bool {
				run, ok := g.f.H.Server.Registry().Tracked(heldAddress)
				return ok && !run.WaitingSince.IsZero()
			})
			g.r.StopAll()

			state := rigs.StateOf(t, g.f.TicketFile(t, "01"))
			res, err := g.f.H.Client.Tickets.Answer(g.ctx, wire.QueueRequest{Address: heldAddress, State: state, Choice: "a"})
			if err != nil || res.Refused || res.Outcome != wire.OutcomeQueued {
				t.Fatalf("answer = %+v, %v; want a queued restart", res, err)
			}

			g.assertClaimHeld(t, heldAddress, login.verdict, queueLabel, 1)
			g.release(t)
			g.waitStarts(t, queueLabel, 2)
		})
	}
}

// Large: a forked follow-on could start straight after its parent's turn, past the blocked login; only the real
// scheduler makes that claim.
func TestClaudeLoginBlockedClaimsNoForkedFollowOn(t *testing.T) {
	t.Parallel()
	const followOn = servertest.SchedEpic + "-iter-01a"
	for _, login := range loggedOutOnly {
		t.Run(login.name, func(t *testing.T) {
			t.Parallel()
			g := startResumeRig(t, "pty", nil)
			login.block(g, t)

			servertest.WriteTicketWith(t, g.f.Store, "proj", servertest.SchedEpic, "01a", "rest",
				servertest.TicketOpts{Parent: "01"})
			servertest.CommitWork(t, g.turn(queueLabel), "01")
			rigs.ReportFinished(t, g.f, "01")
			g.r.Finish(queueLabel)

			g.assertClaimHeld(t, heldAddress+"a", login.verdict, followOn, 0)
			g.release(t)
			g.waitStarts(t, followOn, 1)
		})
	}
}

// Large: an automatic recovery could relaunch a paused ticket while the login is blocked; only the server's
// recovery loop runs the remedy after a real pause.
func TestClaudeLoginBlockedRunsNoAutomaticRecovery(t *testing.T) {
	t.Parallel()
	for _, login := range loggedOutOnly {
		t.Run(login.name, func(t *testing.T) {
			t.Parallel()
			ended := make(chan struct{})
			end := sync.OnceFunc(func() { close(ended) })
			relaunch := recovery.Entry{
				ID: "TEST", Type: events.Paused, Kind: events.IterationError,
				Executor: recovery.ExecutorRule, Authority: recovery.AuthorityLow, Enabled: true,
				Verbs: []string{recovery.VerbRelaunch},
				Remedy: func(f recovery.Failure, v recovery.Verbs) error {
					<-ended
					return recovery.Run(v, recovery.Call{Verb: recovery.VerbRelaunch, Address: f.Address})
				},
			}
			g := startResumeRig(t, "pty", nil, func(c *server.Config) {
				c.Recovery = recovery.Catalog{Enabled: true, Entries: []recovery.Entry{relaunch}}
			})
			t.Cleanup(end) // a failure before end() must not hang the server's stop
			login.block(g, t)

			g.pauseGone(t)
			end()

			// The claim hold would stop the agent too, so the pause is what shows
			// that the remedy waits.
			paused := func() bool {
				tk, err := schema.ParseTicket(g.f.TicketFile(t, "01"))
				return err == nil && tk.PausedClass() != ""
			}
			if servertest.Poll(300*time.Millisecond, func() bool { return !paused() }) {
				t.Fatal("the recovery ran during a blocked login")
			}
			if ids := g.r.ResumeIDs(queueLabel); len(ids) != 1 {
				t.Fatalf("starts while blocked = %q, want only the first", ids)
			}

			g.release(t)
			g.waitStarts(t, queueLabel, 2)
		})
	}
}

func TestClaudeLoginBlockedAllowsAPersonsRetry(t *testing.T) {
	t.Parallel()
	for _, login := range startBlocks {
		t.Run(login.name, func(t *testing.T) {
			t.Parallel()
			g := startResumeRig(t, "pty", nil)
			login.block(g, t)
			g.pauseGone(t)

			if res, err := g.f.H.Client.Tickets.Retry(g.ctx, heldAddress, false); err != nil || res.Refused {
				t.Fatalf("retry = %+v, %v", res, err)
			}

			g.waitStarts(t, queueLabel, 2)
		})
	}
}
