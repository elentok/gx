package judgetest_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

const (
	limitedJudge = "proj:epic-a/01"
	judgeLimit   = 30 * time.Minute
	overLimit    = "more than 30 minutes"
)

func trackedRun(t *testing.T, h *servertest.Harness, address string) runs.TrackedRun {
	t.Helper()
	tracked, ok := h.Server.Registry().Tracked(address)
	if !ok {
		t.Fatalf("%s is not tracked", address)
	}
	return tracked
}

// readyJudge waits for the attempt and returns its run, left working.
func readyJudge(t *testing.T, h *servertest.Harness, fake *runnerfake.Runner, store string, attempt int) runs.TrackedRun {
	t.Helper()
	awaitRetry(t, h, fake, store, attempt)
	markJudgeReady(t, h)
	return trackedRun(t, h, limitedJudge)
}

// wantNotStopped checks, right after a pass, that it left the judge alone: the
// pass stops a session before it returns.
func wantNotStopped(t *testing.T, fake *runnerfake.Runner, store string) {
	t.Helper()
	if _, live, err := fake.Find(judgeLabel); err != nil || !live {
		t.Fatalf("judge live = %v, %v, want it left running", live, err)
	}
	if n := judgeAttempts(t, store); n != 0 {
		t.Fatalf("%d attempts spent, want none", n)
	}
}

// stopOverdue runs a pass at now and checks that it stopped run's session.
func stopOverdue(t *testing.T, h *servertest.Harness, fake *runnerfake.Runner, run runs.TrackedRun, now time.Time) {
	t.Helper()
	h.Server.Scheduler().StopOverdueJudges(now)
	s, live, err := fake.Find(judgeLabel)
	if err != nil {
		t.Fatal(err)
	}
	if live && s.ID == run.Session.ID {
		t.Fatal("the overdue judge was not stopped")
	}
}

func TestJudgeLimit_StopsOnlyAnOverdueJudge(t *testing.T) {
	t.Parallel()
	h, fake, store := queueJudge(t, "claude", "2.1.328", watchedJudge)
	first := readyJudge(t, h, fake, store, 1)

	const other, otherLabel = "proj:epic-a/02", "epic-a-iter-02"
	servertest.WriteTicket(t, store, "proj", "epic-a", "02", "second", "")
	servertest.WaitFor(t, 10*time.Second, "the other ticket to queue", func() bool {
		res, err := h.Client.Queue.Add(context.Background(), other, "claude")
		return err == nil && !res.Refused
	})
	servertest.WaitFor(t, 10*time.Second, "the other run", func() bool {
		run, ok := h.Server.Registry().Tracked(other)
		return ok && run.State != runs.Launching && len(fake.Prompts(otherLabel)) == 1
	})

	h.Server.Scheduler().StopOverdueJudges(first.LaunchedAt.Add(judgeLimit - time.Second))
	wantNotStopped(t, fake, store)

	stopOverdue(t, h, fake, first, trackedRun(t, h, other).LaunchedAt.Add(judgeLimit))
	servertest.WaitFor(t, 10*time.Second, "the second attempt", func() bool {
		return len(fake.StartOptions(judgeLabel)) == 2
	})
	if n := judgeAttempts(t, store); n != 1 {
		t.Errorf("%d attempts, want 1", n)
	}
	if got := h.Pushes.Sent(); len(got) != 0 {
		t.Errorf("pushes = %+v, want none for the first attempt", got)
	}
	if _, live, err := fake.Find(otherLabel); err != nil || !live {
		t.Errorf("other run live = %v, %v, want an overdue non-judge left alone", live, err)
	}
}

func TestJudgeLimit_SecondOverdueAttemptPausesRetryExhausted(t *testing.T) {
	t.Parallel()
	h, fake, store := queueJudge(t, "claude", "2.1.328", watchedJudge)
	for attempt := 1; attempt <= 2; attempt++ {
		run := readyJudge(t, h, fake, store, attempt)
		stopOverdue(t, h, fake, run, run.LaunchedAt.Add(judgeLimit))
	}

	wantRetryExhausted(t, h, store, overLimit)
}

func TestJudgeLimit_FinishedJudgeMergesAsDone(t *testing.T) {
	t.Parallel()
	h, fake, store := queueJudge(t, "claude", "2.1.328", watchedJudge)
	run := readyJudge(t, h, fake, store, 1)
	writeFollowUp(t, store)
	updateTicket(t, followUpPath(store), func(tk *schema.Ticket) {
		tk.CurrentJudge = limitedJudge
		tk.JudgeState, tk.JudgeResult = schema.JudgeStateResult, schema.JudgeResultClosedFixed
	})
	updateTicket(t, judgePath(store), func(tk *schema.Ticket) {
		tk.IterationStatus, tk.IterationFinishedAt = schema.IterationStatusFinished, time.Now().UTC()
	})

	stopOverdue(t, h, fake, run, run.LaunchedAt.Add(judgeLimit))

	servertest.WaitStatus(t, judgePath(store), schema.StatusDone)
	if n := judgeAttempts(t, store); n != 0 {
		t.Errorf("%d attempts, want none", n)
	}
}

func TestJudgeLimit_RateLimitHoldRestartsTheClockAtContinue(t *testing.T) {
	t.Parallel()
	// The hold sleeps in 15-second steps, so the gate keeps it waiting.
	dwell, release := servertest.GateDwell()
	release = sync.OnceFunc(release)
	t.Cleanup(release)
	h, fake, store := queueJudge(t, "claude", "2.1.328", watchedJudge, func(_ *runnerfake.Runner, c *server.Config) { dwell(c) })
	run := readyJudge(t, h, fake, store, 1)
	launched := run.LaunchedAt

	fake.SetRateLimit(judgeLabel, time.Now().Add(time.Hour))
	fake.SetState(judgeLabel, agentrunner.StateDone, "")
	servertest.WaitFor(t, 10*time.Second, "the hold", func() bool { return trackedRun(t, h, limitedJudge).RateLimited })
	h.Server.Scheduler().StopOverdueJudges(launched.Add(4 * judgeLimit))
	wantNotStopped(t, fake, store)

	release()
	servertest.WaitFor(t, 20*time.Second, "the continue", func() bool {
		return len(fake.Prompts(judgeLabel)) == 2 && !trackedRun(t, h, limitedJudge).RateLimitResumedAt.IsZero()
	})
	resumed := trackedRun(t, h, limitedJudge).RateLimitResumedAt
	h.Server.Scheduler().StopOverdueJudges(launched.Add(judgeLimit))
	wantNotStopped(t, fake, store)

	stopOverdue(t, h, fake, run, resumed.Add(judgeLimit))
	servertest.WaitFor(t, 10*time.Second, "the second attempt", func() bool {
		return len(fake.StartOptions(judgeLabel)) == 2
	})
	if n := judgeAttempts(t, store); n != 1 {
		t.Errorf("%d attempts, want 1", n)
	}
}

func TestJudgeLimit_FailedStopIsRetried(t *testing.T) {
	t.Parallel()
	h, fake, store := queueJudge(t, "claude", "2.1.328", watchedJudge)
	run := readyJudge(t, h, fake, store, 1)
	fake.SetStopErr(judgeLabel, errors.New("the holder will not die"))

	h.Server.Scheduler().StopOverdueJudges(run.LaunchedAt.Add(judgeLimit))
	wantNotStopped(t, fake, store)

	fake.SetStopErr(judgeLabel, nil)
	stopOverdue(t, h, fake, run, run.LaunchedAt.Add(judgeLimit))

	awaitRetry(t, h, fake, store, 2)
	log, err := ticketlog.ReadLog(judgePath(store))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(log, func(ev ticketlog.LogEvent) bool {
		return ev.Type == ticketlog.EventJudgeAttemptFailed && strings.Contains(ev.Reason, overLimit)
	}) {
		t.Errorf("log = %+v, want a failed attempt with the reason %q", log, overLimit)
	}
}
