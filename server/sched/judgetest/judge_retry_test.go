package judgetest_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/recovery"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets/schema"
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
