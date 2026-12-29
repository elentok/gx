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
	// afterRestart is a turn once restarted is set; by default it reports 01
	// finished.
	afterRestart func(p *servertest.Turn)
	chatSaid     func(string) int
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
			case ff.restarted.Load() && ff.afterRestart != nil:
				ff.afterRestart(p)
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
	detail, err := ff.H.Client.Reads.Detail(ctx, heldAddress)
	if err != nil || detail.Latest == nil {
		t.Fatalf("detail = %+v, %v", detail, err)
	}
	if detail.Latest.Summary != retriesSpentText || strings.Contains(detail.Latest.Text, "prompt gx did not send") {
		t.Fatalf("latest round summary %q, text %q; want the retries reason as the headline", detail.Latest.Summary, detail.Latest.Text)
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

// Large: spent retries could leave the agent running or the ticket unpaused, or block a later Retry; only the
// real scheduler writes that pause and relaunches.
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
// Large: a resolver out of retries could stay running with its parent unpaused, or Retry could reuse its stale
// child; only a real merge takes the finish path.
func TestClaudeLoginHoldPausesTheParentOfAMergeConflictAgentAfterThreeFailedTries(t *testing.T) {
	t.Parallel()
	var resolvers atomic.Int32
	var ff *failingFixture
	ff = newFailingFixture(t, func(f *servertest.SchedFixture, p *servertest.Turn) {
		if rigs.IsResolver(p) {
			resolvers.Add(1)
			rigs.EndTurnWith(t, f.H, p, rigs.APIError401)
			return
		}
		rigs.CommitAndClash(t, f, p)
		rigs.ReportFinished(t, f, "01")
		p.Transcript("done")
	})
	ff.afterRestart = func(p *servertest.Turn) {
		if rigs.IsResolver(p) {
			resolvers.Add(1)
			rigs.ResolveClash(t, p)
		} else {
			rigs.ReportFinished(t, ff.SchedFixture, "01")
		}
		p.Transcript("done")
	}
	ctx, cancel := context.WithTimeout(context.Background(), rigs.DetectWait)
	defer cancel()
	evs := ff.QueueEpic(ctx, t, "01")

	// Also checks the resolver is stopped.
	ff.assertRetriesPause(ctx, t, evs)
	servertest.GitOut(t, ff.FeatureWorktree(t), "rev-parse", "-q", "--verify", "CHERRY_PICK_HEAD")
	for _, path := range ticketFiles(t, ff.Issues) {
		if body := servertest.ReadFile(t, path); path != ff.TicketFile(t, "01") && !strings.Contains(body, "status: claimed") {
			t.Fatalf("conflict child %s is not claimed:\n%s", path, body)
		}
	}

	ff.restarted.Store(true)
	if res, err := ff.H.Client.Tickets.Retry(ctx, heldAddress, false); err != nil || res.Refused {
		t.Fatalf("retry: %+v, %v", res, err)
	}

	// gx cancels the stale child, so the epic can complete.
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "")
	ff.AssertMerged(t, "01")
	if n := resolvers.Load(); n != 2 {
		t.Fatalf("merge-conflict agents = %d, want a new one after Retry", n)
	}
	first := servertest.ReadFile(t, conflictChildFile(t, ff.Issues, "01a"))
	if !strings.Contains(first, "status: cancelled") || !strings.Contains(first, "## Resolution") || !strings.Contains(first, "gx replaced") {
		t.Errorf("first conflict child is not cancelled with a replaced note:\n%s", first)
	}
	if second := servertest.ReadFile(t, conflictChildFile(t, ff.Issues, "01b")); !strings.Contains(second, "status: done") {
		t.Errorf("second conflict child is not done:\n%s", second)
	}
}

// conflictChildFile is the conflict-resolution ticket file with the given id.
func conflictChildFile(t *testing.T, dir, id string) string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, id+"-*.md"))
	if err != nil || len(paths) != 1 {
		t.Fatalf("conflict child %s files = %v (%v), want one", id, paths, err)
	}
	return paths[0]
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
