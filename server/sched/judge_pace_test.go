package sched_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/explainwait"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/runnerfake"
)

var paceStart = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

// paceConfig leaves the pace as the only thing that can hold a judge.
func paceConfig(clock *servertest.RestClock, limit int) func(*server.Config) {
	return func(c *server.Config) {
		c.MaxAgents, c.MaxJudges = 10, 10
		c.JudgeStartsPerHour, c.JudgePaceNow = limit, clock.Now
	}
}

// wantPaced waits until explain says the pace holds addr until next.
func wantPaced(t *testing.T, h *servertest.Harness, _ context.Context, addr string, next time.Time) {
	t.Helper()
	explainwait.For(t, h, addr, "the pace until "+next.Format(time.RFC3339), func(v string) bool {
		return strings.HasPrefix(v, wire.VerdictJudgePacePrefix) && strings.Contains(v, next.Format(time.RFC3339))
	})
}

func TestJudgePace_HoldsPastTheLimitUntilAStartLeavesTheHour(t *testing.T) {
	t.Parallel()
	clock := servertest.NewRestClock(paceStart)
	h, _, ctx := judgeHarness(t, oneOffJudges("01", "02", "03"), map[string]string{"proj": `,"vcs":"none"`}, paceConfig(clock, 2))
	resumeQueue(t, h, ctx)
	waitRuns(t, h, judge1, judge2)
	settled(t, h, judge1, judge2)
	wantPaced(t, h, ctx, judge3, paceStart.Add(time.Hour))
	if ex, err := h.Client.Reads.Explain(ctx, judge3); err != nil || !strings.Contains(ex.Verdict, "limit of 2 ") {
		t.Errorf("explain = %+v, %v; want it to name the hourly limit", ex, err)
	}

	clock.Advance(time.Hour + time.Second)
	waitRuns(t, h, judge1, judge2, judge3)
}

func TestJudgePace_LimitChangesApplyLive(t *testing.T) {
	t.Parallel()
	clock := servertest.NewRestClock(paceStart)
	h, _, ctx := judgeHarness(t, oneOffJudges("01", "02", "03"), map[string]string{"proj": `,"vcs":"none"`}, paceConfig(clock, 2))
	changeSettings(h, func(s *server.Settings) { s.MaxJudges = 1 })
	resumeQueue(t, h, ctx)
	waitRuns(t, h, judge1)
	// The second start is a minute after the first.
	clock.Advance(time.Minute)
	changeSettings(h, func(s *server.Settings) { s.MaxJudges = 2 })
	waitRuns(t, h, judge1, judge2)
	changeSettings(h, func(s *server.Settings) { s.MaxJudges = 10 })
	wantPaced(t, h, ctx, judge3, paceStart.Add(time.Hour))

	// One start must be left for the count to drop below 1: the newest one.
	changeSettings(h, func(s *server.Settings) { s.JudgeStartsPerHour = 1 })
	wantPaced(t, h, ctx, judge3, paceStart.Add(time.Hour+time.Minute))

	changeSettings(h, func(s *server.Settings) { s.JudgeStartsPerHour = 3 })
	waitRuns(t, h, judge1, judge2, judge3)
}

func TestJudgePace_CountsEveryProjectAndHoldsOnlyJudges(t *testing.T) {
	t.Parallel()
	const first, second, ticket = "alpha:one-offs/01", "proj:one-offs/02", "proj:epic-a/04"
	clock := servertest.NewRestClock(paceStart)
	// The ids differ across projects: an agent's name does not carry its project.
	h, _, ctx := judgeHarness(t, []judgeFixture{
		{first, "2026-01-01T00:00:00Z"}, {second, "2026-01-02T00:00:00Z"}, {addr: ticket},
	}, map[string]string{"alpha": `,"vcs":"none"`}, paceConfig(clock, 1))
	resumeQueue(t, h, ctx)
	waitRuns(t, h, first, ticket)
	settled(t, h, first, ticket)
	wantPaced(t, h, ctx, second, paceStart.Add(time.Hour))
}

// Large: a restart could forget the paced starts or count an adopted judge as a new one, which only two real server restarts over the saved record show.
func TestJudgePace_RecordSurvivesARestartAndAdoptionIsNoStart(t *testing.T) {
	t.Parallel()
	clock := servertest.NewRestClock(paceStart)
	h, _, ctx := judgeHarness(t, oneOffJudges("01", "02", "03"), map[string]string{"proj": `,"vcs":"none"`}, func(c *server.Config) {
		paceConfig(clock, 2)(c)
		c.MaxJudges = 1
		// A plain fake cannot reattach, which would make the judge a lost one.
		live := servertest.NewHeadlessFake(nativerunner.VerdictLive)
		live.Runner = c.Runner.(*runnerfake.Runner)
		servertest.WithRunner(live)(c)
	})
	resumeQueue(t, h, ctx)
	waitRuns(t, h, judge1)
	settled(t, h, judge1)

	h.Restart(t)
	waitRuns(t, h, judge1)
	// Adopting the live judge used no start, so one is left.
	changeSettings(h, func(s *server.Settings) { s.MaxJudges = 10 })
	waitRuns(t, h, judge1, judge2)
	wantPaced(t, h, ctx, judge3, paceStart.Add(time.Hour))

	h.Restart(t)
	wantPaced(t, h, ctx, judge3, paceStart.Add(time.Hour))
	// The hold reads from the saved record, so it can show before reclaim has
	// adopted the live judges.
	waitRuns(t, h, judge1, judge2)
	settled(t, h, judge1, judge2)
}

func TestJudgePace_UnreadableRecordReadsAsNoStarts(t *testing.T) {
	t.Parallel()
	clock := servertest.NewRestClock(paceStart)
	h, _, ctx := judgeHarness(t, oneOffJudges("01", "02"), map[string]string{"proj": `,"vcs":"none"`}, paceConfig(clock, 1))
	if err := os.WriteFile(filepath.Join(h.StateDir, "judge-starts.json"), []byte("garbage"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.Restart(t)
	resumeQueue(t, h, ctx)
	waitRuns(t, h, judge1)
	wantPaced(t, h, ctx, judge2, paceStart.Add(time.Hour))
}
