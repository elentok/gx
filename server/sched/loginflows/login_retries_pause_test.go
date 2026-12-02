package loginflows_test

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/claudefake"
)

const retriesSpentText = "Claude login error: the agent still fails after 3 tries. Retry to start it again. Error: authentication_error (status 401)."

type failingFixture struct {
	*servertest.SchedFixture
	continues atomic.Int32
	restarted atomic.Bool
	chatSaid  func(string) int
}

// newFailingFixture is a ticket whose agent keeps ending on a new login error
// while the test request succeeds, until restarted is set. first is its turn
// before any "continue".
func newFailingFixture(t *testing.T, first func(f *servertest.SchedFixture, p *servertest.Turn)) *failingFixture {
	t.Helper()
	fake := claudefake.New(t)
	chat, said := rigs.ChatRecorder(t)
	ff := &failingFixture{chatSaid: said}
	shortRetries := func(c *server.Config) {
		c.ClaudeLogin.RetryDelays = []time.Duration{time.Millisecond, 2 * time.Millisecond, 4 * time.Millisecond}
	}
	ff.SchedFixture = servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		func(f *servertest.SchedFixture, p *servertest.Turn, _ string) {
			switch {
			case ff.restarted.Load():
				rigs.ReportFinished(t, f, "01")
				p.Transcript("done")
			case p.Text == "continue":
				uuid := fmt.Sprintf(`"c%d"`, ff.continues.Add(1))
				rigs.EndTurnWith(t, f.H, p, strings.Replace(rigs.APIError401, `"e1"`, uuid, 1))
			default:
				first(f, p)
			}
		}, rigs.WatchLogin(fake), shortRetries, chat)
	rigs.WaitLoginKnown(t, ff.H)
	return ff
}

// assertRetriesPause waits for the ticket's blocked-pane pause and checks the
// agent is gone, with its branch kept.
func (ff *failingFixture) assertRetriesPause(ctx context.Context, t *testing.T, evs <-chan wire.Event) {
	t.Helper()
	servertest.WaitForEvent(ctx, t, evs, wire.EventIterationPaused, heldAddress)
	servertest.WaitState(t, rigs.DetectWait, "the run to be dropped", func() (bool, string) {
		_, tracked := ff.H.Server.Registry().Tracked(heldAddress)
		return !tracked, ""
	})
	pause, ok := runlog.LatestPauseEvent(filepath.Join(ff.H.TicketStore, "proj"), servertest.SchedEpic, "01")
	if !ok || pause.Kind != string(events.BlockedPane) || pause.Reason != retriesSpentText {
		t.Fatalf("pause = %v, kind %q, reason %q", ok, pause.Kind, pause.Reason)
	}
	if n := ff.continues.Load(); n != 3 {
		t.Fatalf("continue prompts = %d, want 3", n)
	}
	if n := ff.H.LiveAgents(t, servertest.Target{Project: "proj", Epic: servertest.SchedEpic}); n != 0 {
		t.Fatalf("live agents = %d, want the session stopped", n)
	}
	servertest.WaitState(t, rigs.DetectWait, "the pause message", func() (bool, string) {
		return ff.chatSaid(retriesSpentText) == 1, ""
	})
	if branches := ff.Git(t, "branch", "--list", "ralph-loop/*"); strings.TrimSpace(branches) == "" {
		t.Fatal("the paused ticket's branch is gone")
	}
}

func TestClaudeLoginHoldPausesAQueueAgentAfterThreeFailedTries(t *testing.T) {
	t.Parallel()
	ff := newFailingFixture(t, func(f *servertest.SchedFixture, p *servertest.Turn) {
		servertest.CommitWork(t, p, "01")
		rigs.EndTurnWith(t, f.H, p, rigs.APIError401)
	})
	ctx, cancel := context.WithTimeout(context.Background(), rigs.DetectWait)
	defer cancel()
	tickets := ticketFiles(t, ff.Issues)
	evs := ff.QueueEpic(ctx, t, "01")

	ff.assertRetriesPause(ctx, t, evs)
	assertUnmerged(t, ff.SchedFixture)

	if got := ticketFiles(t, ff.Issues); !slices.Equal(got, tickets) {
		t.Fatalf("ticket files = %v, want %v: no investigation", got, tickets)
	}
	d, err := ff.H.Client.Reads.Detail(ctx, heldAddress)
	if err != nil || !slices.Equal(d.Actions, []string{wire.ActionRetry}) {
		t.Fatalf("actions = %v (%v), want Retry only", d.Actions, err)
	}

	ff.restarted.Store(true)
	if res, err := ff.H.Client.Tickets.Retry(ctx, heldAddress, false); err != nil || res.Refused {
		t.Fatalf("retry: %+v, %v", res, err)
	}

	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "")
	ff.AssertMerged(t, "01")
}

// Covers settleRun's check on the finish path's error.
func TestClaudeLoginHoldPausesTheParentOfAMergeConflictAgentAfterThreeFailedTries(t *testing.T) {
	t.Parallel()
	ff := newFailingFixture(t, func(f *servertest.SchedFixture, p *servertest.Turn) {
		if rigs.IsResolver(p) {
			rigs.EndTurnWith(t, f.H, p, rigs.APIError401)
			return
		}
		rigs.CommitAndClash(t, f, p)
		rigs.ReportFinished(t, f, "01")
		p.Transcript("done")
	})
	ctx, cancel := context.WithTimeout(context.Background(), rigs.DetectWait)
	defer cancel()
	evs := ff.QueueEpic(ctx, t, "01")

	ff.assertRetriesPause(ctx, t, evs)
}

// ticketFiles is the epic's tickets, without the logs written beside them.
func ticketFiles(t *testing.T, dir string) []string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	return names
}
