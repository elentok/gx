package judgetest_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/procwatch"
	"github.com/elentok/gx/recovery"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// pausedField is in a judge ticket only while it is paused.
const pausedField = "pause_reason:"

// watchedJudge turns on recovery and the pause push, so a test can see that a
// judge's failure reaches neither.
func watchedJudge(_ *runnerfake.Runner, c *server.Config) {
	c.Recovery = recovery.Catalog{Enabled: true}
	servertest.WithChannel("push", true, nil)(c)
}

func wantNoNewTicket(t *testing.T, store string) {
	t.Helper()
	got, err := filepath.Glob(filepath.Join(store, "proj", "*", "issues", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range got {
		if path != judgePath(store) && path != followUpPath(store) {
			t.Errorf("a ticket was created: %s", path)
		}
	}
}

// awaitRetry is awaitJudgeRun for a later attempt: it fails at once if the
// ticket paused instead.
func awaitRetry(t *testing.T, h *servertest.Harness, fake *runnerfake.Runner, store string, attempt int) {
	t.Helper()
	servertest.WaitFor(t, 10*time.Second, "the attempt or a pause", func() bool {
		return len(fake.StartOptions(judgeLabel)) >= attempt || strings.Contains(readJudgeTicket(t, store), pausedField)
	})
	if body := readJudgeTicket(t, store); strings.Contains(body, pausedField) {
		t.Fatalf("paused before attempt %d: %s", attempt, body)
	}
	awaitJudgeRun(t, h, fake, attempt)
}

// waitRetryExhausted waits for the first pause and checks it is the final one.
func waitRetryExhausted(t *testing.T, store string) {
	t.Helper()
	waitJudgeTicket(t, store, pausedField)
	if want := pausedField + " " + string(events.RetryExhausted); !strings.Contains(readJudgeTicket(t, store), want) {
		t.Fatalf("ticket = %s, want %q", readJudgeTicket(t, store), want)
	}
}

// wantRetryExhausted waits for the final pause, then checks it and that the
// person heard of it once.
func wantRetryExhausted(t *testing.T, h *servertest.Harness, store, reason string) {
	t.Helper()
	waitRetryExhausted(t, store)
	if body := readJudgeTicket(t, store); !strings.Contains(body, reason) {
		t.Errorf("ticket = %s, want the reason %q", body, reason)
	}
	servertest.WaitFor(t, 10*time.Second, "the pause push", func() bool { return len(h.Pushes.Sent()) > 0 })
	if got := h.Pushes.Sent(); len(got) != 1 {
		t.Errorf("pushes = %+v, want only the final pause", got)
	}
	wantNoNewTicket(t, store)
}

func TestJudgeRetry_SecondAttemptSavesItsResult(t *testing.T) {
	t.Parallel()
	h, fake, store := queueJudge(t, "claude", "2.1.328", watchedJudge, func(fake *runnerfake.Runner, _ *server.Config) {
		fake.DieAfterPrompt(judgeLabel, agentrunner.SessionDied("claude exited (code 1)"))
	})
	awaitRetry(t, h, fake, store, 2)
	writeFollowUp(t, store)
	updateTicket(t, followUpPath(store), isCurrent)
	markJudgeReady(t, h)
	const judge = "proj:epic-a/01"
	part, err := h.Client.Judges.Assignment(context.Background(), wirejudges.AssignmentRequest{Judge: judge, Part: 1})
	if err != nil || part.Refused {
		t.Fatalf("read the assignment: %+v, %v", part, err)
	}
	var result wirejudges.Result
	if err := json.Unmarshal([]byte(fixedResult), &result); err != nil {
		t.Fatal(err)
	}
	res, err := h.Client.Judges.Submit(context.Background(), wirejudges.SubmitRequest{Judge: judge, FollowUp: "proj:follow-ups/07", Result: result})
	if err != nil || res.Refused {
		t.Fatalf("submit: %+v, %v", res, err)
	}
	fake.Finish(judgeLabel)

	servertest.WaitStatus(t, judgePath(store), schema.StatusDone)
	if got := h.Pushes.Sent(); len(got) != 0 {
		t.Errorf("pushes = %+v, want none", got)
	}
	if body := readJudgeTicket(t, store); strings.Contains(body, pausedField) {
		t.Errorf("ticket = %s, want no pause", body)
	}
	wantNoNewTicket(t, store)
}

// Large: a judge blocked on a prompt twice could retry forever instead of pausing, which needs a full server judge run through two real attempts.
func TestJudgeRetry_BlockedTwicePausesRetryExhausted(t *testing.T) {
	t.Parallel()
	h, fake, store := queueJudge(t, "claude", "2.1.328", watchedJudge)
	const prompt = "waiting on a prompt"
	for attempt := 1; attempt <= 2; attempt++ {
		awaitRetry(t, h, fake, store, attempt)
		markJudgeReady(t, h)
		fake.SetState(judgeLabel, agentrunner.StateBlocked, prompt)
	}

	wantRetryExhausted(t, h, store, prompt)
	if n := len(fake.StartOptions(judgeLabel)); n != 2 {
		t.Errorf("%d starts, want 2", n)
	}
}

// Large: a second failed judge attempt could retry again or pause with the wrong reason, which needs a full server judge run through two real attempts.
func TestJudgeRetry_SecondFailurePausesRetryExhausted(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		ready  bool
		state  agentrunner.State
		reason string
	}{
		"never ready":         {state: agentrunner.StateIdle, reason: turnEndedUnready},
		"agent died":          {state: agentrunner.StateDone, reason: exitedUnready},
		"turn with no result": {ready: true, state: agentrunner.StateDone, reason: noResult},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, fake, store := queueJudge(t, "claude", "2.1.328", watchedJudge)
			for attempt := 1; attempt <= 2; attempt++ {
				awaitRetry(t, h, fake, store, attempt)
				if tc.ready {
					markJudgeReady(t, h)
				}
				fake.SetState(judgeLabel, tc.state, "")
			}

			wantRetryExhausted(t, h, store, tc.reason)
			if n := len(fake.StartOptions(judgeLabel)); n != 2 {
				t.Errorf("%d starts, want 2", n)
			}
		})
	}
}

func TestJudgeRetry_LaunchThatFailsTwicePausesRetryExhausted(t *testing.T) {
	t.Parallel()
	h, fake, store := queueJudge(t, "claude", "2.1.327", watchedJudge)

	wantRetryExhausted(t, h, store, "launch failed: a judge needs Claude Code 2.1.328 or later")
	if starts := fake.StartOptions(judgeLabel); len(starts) != 0 {
		t.Errorf("starts = %+v, want none", starts)
	}
}

// failingStarts is a runner whose first starts fail. The fake still records
// each one, so its start count is the attempt count.
type failingStarts struct {
	*runnerfake.Runner
	left atomic.Int32
}

func (r *failingStarts) Start(opts agentrunner.StartOptions) (agentrunner.Session, error) {
	if r.left.Add(-1) >= 0 {
		r.SetStartErr(opts.Label, errors.New("codex broke"))
		defer r.SetStartErr(opts.Label, nil)
	}
	return r.Runner.Start(opts)
}

// queueCodexJudge queues a watched Codex judge whose first failures starts fail.
func queueCodexJudge(t *testing.T, failures int32) (*servertest.Harness, *runnerfake.Runner, string) {
	t.Helper()
	_, login := withCodexLogin(t, true)
	return queueJudge(t, "codex", "unknown", login, watchedJudge, func(f *runnerfake.Runner, c *server.Config) {
		r := &failingStarts{Runner: f}
		r.left.Store(failures)
		servertest.WithRunner(r)(c)
	})
}

func TestJudgeRetry_CodexLaunchThatFailsOnceIsRetriedQuietly(t *testing.T) {
	t.Parallel()
	h, fake, store := queueCodexJudge(t, 1)

	awaitRetry(t, h, fake, store, 2)

	if n := judgeAttempts(t, store); n != 1 {
		t.Errorf("%d attempts, want 1", n)
	}
	if got := h.Pushes.Sent(); len(got) != 0 {
		t.Errorf("pushes = %+v, want none", got)
	}
	wantNoNewTicket(t, store)
}

func TestJudgeRetry_CodexLaunchThatFailsTwicePausesRetryExhausted(t *testing.T) {
	t.Parallel()
	h, fake, store := queueCodexJudge(t, 2)

	wantRetryExhausted(t, h, store, "codex broke")

	if n := len(fake.StartOptions(judgeLabel)); n != 2 {
		t.Errorf("%d starts, want 2", n)
	}
	if n := judgeAttempts(t, store); n != 1 {
		t.Errorf("%d attempts, want 1", n)
	}
}

func judgeAttempts(t *testing.T, store string) int {
	t.Helper()
	log, err := ticketlog.ReadLog(judgePath(store))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, ev := range log {
		if ev.Type == ticketlog.EventJudgeAttemptFailed {
			n++
		}
	}
	return n
}

// failOnce ends the running attempt without a result and waits for its retry,
// which only an unspent retry allows.
func failOnce(t *testing.T, h *servertest.Harness, fake *runnerfake.Runner, store string, next int) {
	t.Helper()
	fake.SetState(judgeLabel, agentrunner.StateIdle, "")
	awaitRetry(t, h, fake, store, next)
}

func stormStopJudge(t *testing.T, h *servertest.Harness) {
	t.Helper()
	tracked, ok := h.Server.Registry().Tracked("proj:epic-a/01")
	if !ok {
		t.Fatal("judge run not tracked")
	}
	storm := procwatch.Storm{Descendants: 812, Limit: 500, Rule: procwatch.RuleStreak}
	if err := h.Server.Budget().Stopper().StormStop(tracked, storm); err != nil {
		t.Fatal(err)
	}
}

// Large: a rate limit could burn a judge attempt, which needs a full server judge run through a limit hold and its retries.
func TestJudgeRetry_RateLimitSpendsNoAttempt(t *testing.T) {
	t.Parallel()
	h, fake, store := queueJudge(t, "claude", "2.1.328", watchedJudge)
	awaitJudgeRun(t, h, fake, 1)
	markJudgeReady(t, h)

	// A reset already past makes the hold prompt again at once.
	fake.SetRateLimit(judgeLabel, time.Now().Add(-time.Hour))
	fake.SetState(judgeLabel, agentrunner.StateDone, "")
	servertest.WaitFor(t, 10*time.Second, "the prompt after the reset", func() bool {
		return len(fake.Prompts(judgeLabel)) == 2
	})
	if n := judgeAttempts(t, store); n != 0 {
		t.Errorf("%d attempts spent on a rate limit, want none", n)
	}
	fake.SetRateLimit(judgeLabel, time.Time{})

	failOnce(t, h, fake, store, 2)
	markJudgeReady(t, h)
	fake.Finish(judgeLabel)
	waitRetryExhausted(t, store)
}

// Large: a budget stop could spend a judge attempt or never reopen the ticket, which needs a full server judge run through a budget kill and override.
func TestJudgeRetry_BudgetStopReopensWithoutAnAttempt(t *testing.T) {
	t.Parallel()
	h, fake, store := queueJudge(t, "claude", "2.1.328", watchedJudge, func(_ *runnerfake.Runner, c *server.Config) {
		c.BudgetHardLimit = 5
		c.BudgetKillGrace = time.Millisecond
		c.BudgetPollInterval = time.Hour
	})
	awaitJudgeRun(t, h, fake, 1)
	markJudgeReady(t, h)

	h.Server.Budget().RecordSpend("other", 6)
	h.Server.Budget().PollBudget()

	servertest.WaitStatus(t, judgePath(store), schema.StatusOpen)
	servertest.WaitFor(t, 10*time.Second, "the run to end", func() bool { return len(h.Server.Runs()) == 0 })
	if n := judgeAttempts(t, store); n != 0 {
		t.Errorf("%d attempts spent on a budget stop, want none", n)
	}
	wantNoNewTicket(t, store)

	if res, err := h.Server.Budget().OverrideAt(time.Now()); err != nil || res.Refused {
		t.Fatalf("override: %+v, %v", res, err)
	}
	awaitRetry(t, h, fake, store, 2)
	failOnce(t, h, fake, store, 3)
	fake.Finish(judgeLabel)
}

func TestJudgeRetry_ProcessStormCountsAsAnAttempt(t *testing.T) {
	t.Parallel()
	h, fake, store := queueJudge(t, "claude", "2.1.328", watchedJudge)
	awaitJudgeRun(t, h, fake, 1)

	stormStopJudge(t, h)
	awaitRetry(t, h, fake, store, 2)
	if n := judgeAttempts(t, store); n != 1 {
		t.Errorf("%d attempts, want 1", n)
	}
	stormStopJudge(t, h)

	wantRetryExhausted(t, h, store, "812")
}

func TestJudgeRetry_StopOfAFinishedJudgeStillMergesIt(t *testing.T) {
	t.Parallel()
	h, fake, store := queueJudge(t, "claude", "2.1.328", watchedJudge)
	awaitJudgeRun(t, h, fake, 1)
	markJudgeReady(t, h)
	writeFollowUp(t, store)
	updateTicket(t, followUpPath(store), func(tk *schema.Ticket) {
		tk.CurrentJudge = "proj:epic-a/01"
		tk.JudgeState, tk.JudgeResult = schema.JudgeStateResult, schema.JudgeResultClosedFixed
	})
	updateTicket(t, judgePath(store), func(tk *schema.Ticket) {
		tk.IterationStatus, tk.IterationFinishedAt = schema.IterationStatusFinished, time.Now().UTC()
	})

	stormStopJudge(t, h)

	servertest.WaitStatus(t, judgePath(store), schema.StatusDone)
	if n := judgeAttempts(t, store); n != 0 {
		t.Errorf("%d attempts, want none", n)
	}
}

func TestJudgeRetry_UnreclaimableHandleCountsAsAnAttempt(t *testing.T) {
	t.Parallel()
	h, fake, store := queueJudge(t, "claude", "2.1.328", watchedJudge,
		losingJudge(nativerunner.VerdictLive, errors.New("reattach broke")))
	awaitJudgeRun(t, h, fake, 1)

	h.Restart(t)

	awaitRetry(t, h, fake, store, 2)
	if n := judgeAttempts(t, store); n != 1 {
		t.Errorf("%d attempts, want 1", n)
	}

	h.Restart(t)

	waitRetryExhausted(t, store)
	waitJudgeTicket(t, store, "reattach broke")
	wantNoNewTicket(t, store)
}

// Large: a restart that loses the judge could spend an attempt, which needs a real server restart between judge attempts.
func TestJudgeRetry_RestartOfALostJudgeSpendsNoAttempt(t *testing.T) {
	t.Parallel()
	h, fake, store := queueJudge(t, "claude", "2.1.328", watchedJudge, losingJudge(nativerunner.VerdictDied, nil))
	awaitJudgeRun(t, h, fake, 1)

	h.Restart(t)

	awaitRetry(t, h, fake, store, 2)
	failOnce(t, h, fake, store, 3)
	fake.Finish(judgeLabel)
}

// Large: a restart could reset the attempt count and allow endless retries, which needs a real server restart between judge attempts.
func TestJudgeRetry_AttemptCountSurvivesARestart(t *testing.T) {
	t.Parallel()
	h, fake, store := queueJudge(t, "claude", "2.1.328", losingJudge(nativerunner.VerdictDied, nil),
		func(fake *runnerfake.Runner, _ *server.Config) {
			fake.DieAfterPrompt(judgeLabel, agentrunner.SessionDied("claude exited (code 1)"))
		})
	awaitRetry(t, h, fake, store, 2)

	h.Restart(t)

	awaitRetry(t, h, fake, store, 3)
	fake.SetState(judgeLabel, agentrunner.StateIdle, "")
	waitRetryExhausted(t, store)
	if n := len(fake.StartOptions(judgeLabel)); n != 3 {
		t.Errorf("%d starts, want 3", n)
	}
}
