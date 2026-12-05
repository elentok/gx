package judgetest_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets/schema"
)

const secondJudgeLabel = "epic-a-iter-02"

// skipping marks the judge tickets ids to skip the pace, before the server
// reads them.
func skipping(t *testing.T, ids ...string) seed {
	return func(_ *runnerfake.Runner, c *server.Config) {
		for _, id := range ids {
			updateTicket(t, filepath.Join(c.TicketStore, "proj", "epic-a", "issues", id+"-judge.md"),
				func(tk *schema.Ticket) { tk.SkipJudgePace = true })
		}
	}
}

// pacedByMark holds every paced judge on the 5-hour mark.
func pacedByMark(t *testing.T) seed {
	return claudeSample(t, sample(0, usageWindow(75, inFuture(time.Hour)), nil))
}

func waitExplain(t *testing.T, h *servertest.Harness, address, what string, ok func(verdict string) bool) {
	t.Helper()
	var ex wire.Explanation
	var err error
	if !servertest.Poll(10*time.Second, func() bool {
		ex, err = h.Client.Reads.Explain(context.Background(), address)
		return err == nil && ok(ex.Verdict)
	}) {
		t.Fatalf("explain %s = %+v, %v; want %s", address, ex, err, what)
	}
}

func waitStarted(t *testing.T, fake *runnerfake.Runner, label string) {
	t.Helper()
	servertest.WaitFor(t, 10*time.Second, "the start of "+label, func() bool { return len(fake.StartOptions(label)) == 1 })
}

func TestJudgeSkipPace_StartCountsTowardTheHourlyLimit(t *testing.T) {
	t.Parallel()
	twoPerHour := func(_ *runnerfake.Runner, c *server.Config) { c.MaxJudges, c.JudgeStartsPerHour = 4, 2 }
	h, fake, _ := queueJudges(t, []string{"01", "02", "03", "04"}, "claude", "2.1.328", watchedJudge, twoPerHour,
		skipping(t, "01", "04"))

	waitStarted(t, fake, judgeLabel)
	waitStarted(t, fake, secondJudgeLabel)
	waitStarted(t, fake, "epic-a-iter-04")
	waitExplain(t, h, "proj:epic-a/03", "the hourly limit", func(v string) bool {
		return strings.HasPrefix(v, wire.VerdictJudgePacePrefix) && strings.Contains(v, "hourly limit")
	})
}

// The first judge's two attempts hold the only slot, under a mark that holds
// every paced judge.
func TestJudgeSkipPace_SecondAttemptSkipsAndMaxJudgesStillHolds(t *testing.T) {
	t.Parallel()
	oneSlot := func(_ *runnerfake.Runner, c *server.Config) { c.MaxJudges = 1 }
	h, fake, store := queueJudges(t, []string{"01", "02"}, "claude", "2.1.328", watchedJudge, oneSlot,
		pacedByMark(t), skipping(t, "01", "02"))
	awaitJudgeRun(t, h, fake, 1)
	waitExplain(t, h, "proj:epic-a/02", "the concurrency cap", func(v string) bool { return v == wire.VerdictConcurrencyCap })

	failOnce(t, h, fake, store, 2)
	fake.SetState(judgeLabel, agentrunner.StateIdle, "")
	waitRetryExhausted(t, store)

	waitStarted(t, fake, secondJudgeLabel)
}

func TestJudgeSkipPace_UsageStopStillHolds(t *testing.T) {
	t.Parallel()
	h, _, _ := queueJudge(t, "claude", "2.1.328",
		claudeSample(t, sample(0, usageWindow(99, inFuture(time.Hour)), nil)), skipping(t, "01"))

	waitExplain(t, h, judgeAddr, "the usage stop", func(v string) bool {
		return strings.HasPrefix(v, wire.VerdictUsagePrefixClaude)
	})
}

func TestJudgeSkipPace_RateLimitStillHolds(t *testing.T) {
	t.Parallel()
	oneSlot := func(_ *runnerfake.Runner, c *server.Config) { c.MaxJudges = 1 }
	h, fake, _ := queueJudges(t, []string{"01", "02"}, "claude", "2.1.328", watchedJudge, oneSlot,
		skipping(t, "01", "02"))
	awaitJudgeRun(t, h, fake, 1)
	fake.SetLimitedUnknownReset(judgeLabel)
	fake.SetState(judgeLabel, agentrunner.StateDone, "")
	waitExplain(t, h, judgeAddr, "the rate-limit hold", func(v string) bool { return v == wire.VerdictRateLimited })

	next := *h.Server.Settings().Load()
	next.MaxJudges = 2
	h.Server.Settings().Store(&next)

	waitExplain(t, h, "proj:epic-a/02", "the rate-limit hold", func(v string) bool { return v == wire.VerdictRateLimited })
	if n := len(fake.StartOptions(secondJudgeLabel)); n != 0 {
		t.Errorf("%d starts of the second judge under the rate limit, want none", n)
	}
}
