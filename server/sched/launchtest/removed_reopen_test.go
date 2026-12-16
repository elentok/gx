package launchtest_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
)

// restartRemovedWithDeadAgent stages a dead, workless Agent for ticket 01 of an
// epic that was queued and removed behind a paused queue, then restarts. Ticket
// 02 of the epic stays open. It returns the harness, the fake and ticket 01.
func restartRemovedWithDeadAgent(t *testing.T) (*servertest.Harness, *servertest.HeadlessFake, string, string) {
	t.Helper()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "epic-a", "02", "second", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	fake := servertest.NewHeadlessFake(nativerunner.VerdictDied)
	h := servertest.StartWithStore(t, store, servertest.WithRunner(fake),
		func(c *server.Config) { c.PollInterval = 50 * time.Millisecond })
	ctx := context.Background()
	if _, err := h.Client.Queue.Pause(ctx); err != nil {
		t.Fatal(err)
	}
	if res, err := h.Client.Queue.Add(ctx, "proj:epic-a", ""); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	if res, err := h.Client.Queue.Remove(ctx, "proj:epic-a"); err != nil || res.Refused {
		t.Fatalf("remove: %+v, %v", res, err)
	}
	_, ticketPath := leaveIterationWith(t, h, store, repo, runnerOf(true), func(string) {})
	stampRun(t, h, runnerOf(true), deadSession(true))
	h.Restart(t)
	return h, fake, store + "/proj/epic-a/issues/02-second.md", ticketPath
}

// assertOnlyTicket01Restarts waits for ticket 01 to be claimed by a new Agent
// after the resume and checks ticket 02 never left open.
func assertOnlyTicket01Restarts(t *testing.T, h *servertest.Harness, fake *servertest.HeadlessFake, second, first string) {
	t.Helper()
	// The reclaim owes the relaunch before it reopens, so a resume after the
	// reopen finds it already written.
	waitStatus(t, first, schema.StatusOpen)
	if _, err := h.Client.Queue.Resume(context.Background()); err != nil {
		t.Fatal(err)
	}
	servertest.WaitFor(t, 20*time.Second, "a new Agent for ticket 01", func() bool {
		_, ok, _ := fake.Find("epic-a-iter-01")
		tk, err := schema.ParseTicket(first)
		return ok && err == nil && tk.Status == schema.StatusClaimed
	})
	h.Server.Scheduler().ClaimNext()
	if body := servertest.ReadFile(t, second); !strings.Contains(body, "status: open") {
		t.Errorf("ticket 02 left open? got:\n%s", body)
	}
}

func TestRemovedEpic_DeadEmptyClaimGetsANewAgentAndNothingElseStarts(t *testing.T) {
	t.Parallel()
	h, fake, second, first := restartRemovedWithDeadAgent(t)
	assertOnlyTicket01Restarts(t, h, fake, second, first)
}

func TestRemovedEpic_OwedRelaunchSurvivesASecondRestartWhilePaused(t *testing.T) {
	t.Parallel()
	h, fake, second, first := restartRemovedWithDeadAgent(t)
	servertest.WaitFor(t, 20*time.Second, "ticket 01 to be reopened", func() bool {
		tk, err := schema.ParseTicket(first)
		return err == nil && tk.Status == schema.StatusOpen
	})
	h.Restart(t)
	assertOnlyTicket01Restarts(t, h, fake, second, first)
}
