package loginflows_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/procwatch"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/claudefake"
)

// heldResolver is a ticket whose merge conflicts, and whose merge-conflict agent
// ends on a login error. Its "continue" reports on continued, then resolves.
func heldResolver(t *testing.T, fake *claudefake.Fake) (f *servertest.SchedFixture, continued chan claudeauth.Snapshot) {
	t.Helper()
	continued = make(chan claudeauth.Snapshot, 8)
	f = servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		func(f *servertest.SchedFixture, p *servertest.Turn, _ string) {
			switch {
			case p.Text == "continue":
				continued <- f.H.Server.ClaudeLogin().Snapshot()
				rigs.ResolveClash(t, p)
				p.Transcript("done")
			case rigs.IsResolver(p):
				rigs.EndTurnWith(t, f.H, p, rigs.APIError401)
			default:
				rigs.CommitAndClash(t, f, p)
				rigs.ReportFinished(t, f, "01")
				p.Transcript("done")
			}
		}, rigs.WatchLogin(fake))
	rigs.WaitLoginKnown(t, f.H)
	rigs.HangTests(fake)
	return f, continued
}

// Large: a held resolver could be settled early or sent "continue" twice, so the merge breaks; only a real git
// conflict runs the merge path around the hold.
func TestClaudeLoginHoldKeepsAMergeConflictAgentUntilTheLoginWorks(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f, continued := heldResolver(t, fake)
	ctx, cancel := context.WithTimeout(context.Background(), rigs.DetectWait)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	rigs.WaitHolds(t, f, events.LoginHeld, 1)

	failThenKeepHeld(ctx, t, f.H, fake, claudefake.APIRefresh401, "unclear")

	assertHeld(t, f.H, heldAddress, f.TicketFile(t, "01"), "authentication_error")
	if n := len(continued); n != 0 {
		t.Fatalf("continue prompts during the hold = %d", n)
	}

	succeedTest(ctx, t, f.H, fake)

	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "")
	f.AssertMerged(t, "01")
	assertContinuedOnce(t, continued)
	want := []string{string(events.LoginHeld), string(events.Resumed)}
	if got := loginEvents(t, f.H, servertest.SchedEpic); !slices.Equal(got, want) {
		t.Fatalf("run log = %v, want %v", got, want)
	}
}

// Large: a server stop could abort the held resolver's cherry-pick or kill its agent; only a real stop over a
// real git conflict shows what is left.
func TestClaudeLoginHoldKeepsTheCherryPickOnAServerStop(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f, continued := heldResolver(t, fake)
	ctx, cancel := context.WithTimeout(context.Background(), rigs.DetectWait)
	defer cancel()
	f.QueueEpic(ctx, t, "01")
	rigs.WaitHolds(t, f, events.LoginHeld, 1)
	stops := f.H.Stops()

	if err := f.H.Stop(); err != nil {
		t.Fatal(err)
	}
	if !f.H.Server.WaitSettled(10 * time.Second) {
		t.Fatal("the held run did not end with the server")
	}

	assertHeld(t, f.H, heldAddress, f.TicketFile(t, "01"), "authentication_error")
	servertest.GitOut(t, f.FeatureWorktree(t), "rev-parse", "-q", "--verify", "CHERRY_PICK_HEAD")
	if branches := f.Git(t, "branch", "--list", "ralph-loop/*"); strings.TrimSpace(branches) == "" {
		t.Fatal("the held ticket's branch is gone")
	}
	if got := f.H.Stops(); got != stops {
		t.Fatalf("agent stops = %d, want %d: the conflict agent was stopped", got, stops)
	}
	if n := len(continued); n != 0 {
		t.Fatalf("continue prompts = %d, want none", n)
	}
}

// A budget kill and a process storm mark the run the same way.
// Large: a gx stop could miss a held resolver, which then continues on login success; only the real scheduler's
// stop reaches a run inside the merge.
func TestClaudeLoginHoldOfAMergeConflictAgentEndsOnAGxStop(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f, continued := heldResolver(t, fake)
	ctx, cancel := context.WithTimeout(context.Background(), rigs.DetectWait)
	defer cancel()
	f.QueueEpic(ctx, t, "01")
	rigs.WaitHolds(t, f, events.LoginHeld, 1)
	run, _ := f.H.Server.Registry().Tracked(heldAddress)

	if err := f.H.Server.Budget().Stopper().StormStop(run, procwatch.Storm{}); err != nil {
		t.Logf("stop: %v", err) // a dead holder's session may refuse the stop
	}
	succeedTest(ctx, t, f.H, fake)

	servertest.WaitState(t, rigs.DetectWait, "the end of the stopped run, or a continue", func() (bool, string) {
		_, tracked := f.H.Server.Registry().Tracked(heldAddress)
		return !tracked || len(continued) > 0, fmt.Sprintf("tracked %v, continues %d", tracked, len(continued))
	})
	if n := len(continued); n != 0 {
		t.Fatalf("continue prompts after the stop = %d, want none", n)
	}
	if body := servertest.ReadFile(t, f.TicketFile(t, "01")); !strings.Contains(body, "status: paused") {
		t.Fatalf("stopped ticket is not paused:\n%s", body)
	}
}

// Large: a login error on a finish check's re-prompt could miss the registry or fail the ticket; only the real
// scheduler's finish path has that turn.
func TestClaudeLoginHoldInAFinishCheckShowsInTheRegistry(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	continued := make(chan claudeauth.Snapshot, 8)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		func(f *servertest.SchedFixture, p *servertest.Turn, _ string) {
			switch {
			case p.Text == "continue":
				continued <- f.H.Server.ClaudeLogin().Snapshot()
				p.Transcript("done")
				rigs.ReportFinished(t, f, "01")
			case strings.HasPrefix(p.Text, "Your last turn ended with a tool call written as plain text"):
				servertest.CommitWork(t, p, "01")
				rigs.EndTurnWith(t, f.H, p, rigs.APIError401)
			default:
				p.Transcript("Bash({")
			}
		}, rigs.WatchLogin(fake))
	rigs.WaitLoginKnown(t, f.H)
	rigs.HangTests(fake)
	ctx, cancel := context.WithTimeout(context.Background(), rigs.DetectWait)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	rigs.WaitHolds(t, f, events.LoginHeld, 1)

	failThenKeepHeld(ctx, t, f.H, fake, claudefake.APIRefresh401, "unclear")

	assertHeld(t, f.H, heldAddress, f.TicketFile(t, "01"), "authentication_error")

	succeedTest(ctx, t, f.H, fake)

	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "")
	f.AssertMerged(t, "01")
	assertContinuedOnce(t, continued)
}
