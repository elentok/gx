package judgetest_test

import (
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/explainwait"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/runnerfake"
)

// twoStartsOneAtATime lets the first of two judges use both starts of the hour.
func twoStartsOneAtATime(_ *runnerfake.Runner, c *server.Config) {
	c.MaxJudges, c.JudgeStartsPerHour = 1, 2
}

// waitSecondJudgePaced waits until the pace holds the second judge.
func waitSecondJudgePaced(t *testing.T, h *servertest.Harness) {
	t.Helper()
	explainwait.For(t, h, "proj:epic-a/02", "the pace to hold the second judge", func(v string) bool {
		return strings.HasPrefix(v, wire.VerdictJudgePacePrefix)
	})
}

func TestJudgePace_SecondAttemptUsesAStart(t *testing.T) {
	t.Parallel()
	h, fake, store := queueJudges(t, []string{"01", "02"}, "claude", "2.1.328", watchedJudge, twoStartsOneAtATime)
	awaitJudgeRun(t, h, fake, 1)
	failOnce(t, h, fake, store, 2)
	fake.SetState(judgeLabel, agentrunner.StateIdle, "")
	waitRetryExhausted(t, store)

	waitSecondJudgePaced(t, h)
}

func TestJudgePace_FailedLaunchUsesAStart(t *testing.T) {
	t.Parallel()
	h, _, store := queueJudges(t, []string{"01", "02"}, "claude", "2.1.327", watchedJudge, twoStartsOneAtATime)
	waitRetryExhausted(t, store)

	waitSecondJudgePaced(t, h)
}
