package judgetest_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/runnerfake"
)

const judgeAddr = "proj:epic-a/01"

type seed = func(*runnerfake.Runner, *server.Config)

func inFuture(d time.Duration) int64 { return time.Now().Add(d).Unix() }

func usageWindow(used float64, resets int64) *nativerunner.UsageWindow {
	return &nativerunner.UsageWindow{UsedPercentage: used, ResetsAt: resets}
}

// sample is a usage record seen age ago.
func sample(age time.Duration, fiveHour, weekly *nativerunner.UsageWindow) nativerunner.UsageRecord {
	return nativerunner.UsageRecord{SeenAt: time.Now().Add(-age), FiveHour: fiveHour, SevenDay: weekly}
}

func claudeSample(t *testing.T, rec nativerunner.UsageRecord) seed {
	return func(_ *runnerfake.Runner, c *server.Config) { rigs.WithUsageSample(t, rec)(c) }
}

func codexSample(t *testing.T, rec nativerunner.UsageRecord) seed {
	return func(_ *runnerfake.Runner, c *server.Config) { rigs.WithCodexUsageSample(t, rec)(c) }
}

// timedWindow is a window of a timed reading received age ago.
func timedWindow(age time.Duration, used float64, resets int64) *wire.LimitWindow {
	return &wire.LimitWindow{UsedPercentage: used, ResetsAt: resets, ReceivedAt: time.Now().Add(-age).Unix()}
}

func claudeReading(t *testing.T, report wire.LimitsReport) seed {
	return func(_ *runnerfake.Runner, c *server.Config) {
		if err := limits.SeedState(c.StateDir, report); err != nil {
			t.Fatal(err)
		}
	}
}

func codexWeeklyReading(t *testing.T, w *wire.LimitWindow) seed {
	return func(_ *runnerfake.Runner, c *server.Config) {
		id := wire.LimitIDCodexWeekly
		err := limits.SeedHistory(c.StateDir, map[string][]wire.LimitSample{id: {{
			LimitID: id, UsedPercentage: w.UsedPercentage, ResetsAt: w.ResetsAt, ReceivedAt: w.ReceivedAt,
		}}})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// waitHeld waits until the pace holds the judge for the mark's reason, with
// next as the next start.
func waitHeld(t *testing.T, h *servertest.Harness, cause string, next int64) {
	t.Helper()
	want := wire.VerdictJudgePacePrefix + cause + ", next start " + time.Unix(next, 0).UTC().Format(time.RFC3339)
	var ex wire.Explanation
	var err error
	if !servertest.Poll(10*time.Second, func() bool {
		ex, err = h.Client.Reads.Explain(context.Background(), judgeAddr)
		return err == nil && ex.Verdict == want
	}) {
		t.Fatalf("explain = %+v, %v; want %q", ex, err, want)
	}
}

func TestJudgeStopMark_Holds(t *testing.T) {
	t.Parallel()
	soon, later := inFuture(time.Hour), inFuture(48*time.Hour)
	past := inFuture(-time.Hour)
	const (
		fiveHour = "the 5-hour mark of 70% is reached (75% of the 5-hour window)"
		weekly   = "the weekly mark of 80% is reached (85% of the weekly window)"
	)
	tests := []struct {
		name  string
		seeds []seed
		cause string
		next  int64
	}{
		{"five hour", []seed{claudeSample(t, sample(0, usageWindow(75, soon), nil))}, fiveHour, soon},
		{"weekly", []seed{claudeSample(t, sample(0, nil, usageWindow(85, later)))}, weekly, later},
		{
			"exactly at the mark",
			[]seed{claudeSample(t, sample(0, usageWindow(70, soon), nil))},
			"the 5-hour mark of 70% is reached (70% of the 5-hour window)", soon,
		},
		{"both marks", []seed{claudeSample(t, sample(0, usageWindow(75, soon), usageWindow(85, later)))}, weekly, later},
		{
			"newer reading over a sample",
			[]seed{
				claudeSample(t, sample(time.Hour, usageWindow(40, soon), nil)),
				claudeReading(t, wire.LimitsReport{FiveHour: timedWindow(0, 75, soon)}),
			},
			fiveHour, soon,
		},
		{"reading alone", []seed{claudeReading(t, wire.LimitsReport{FiveHour: timedWindow(0, 75, soon)})}, fiveHour, soon},
		{
			"newer reading at the usage limit",
			[]seed{
				claudeSample(t, sample(time.Hour, usageWindow(40, soon), nil)),
				claudeReading(t, wire.LimitsReport{FiveHour: timedWindow(0, 99, soon)}),
			},
			"the 5-hour mark of 70% is reached (99% of the 5-hour window)", soon,
		},
		{
			"sample lacks the window",
			[]seed{
				claudeSample(t, sample(0, usageWindow(40, soon), nil)),
				claudeReading(t, wire.LimitsReport{SevenDay: timedWindow(time.Hour, 85, later)}),
			},
			weekly, later,
		},
		{
			"past reset on the other window",
			[]seed{claudeSample(t, sample(0, usageWindow(75, soon), usageWindow(85, past)))},
			fiveHour, soon,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h, _, _ := queueJudge(t, "claude", "2.1.328", tt.seeds...)
			waitHeld(t, h, tt.cause, tt.next)
		})
	}
}

func TestJudgeStopMark_Starts(t *testing.T) {
	t.Parallel()
	soon, past := inFuture(time.Hour), inFuture(-time.Hour)
	tests := []struct {
		name  string
		seeds []seed
	}{
		{"below the mark", []seed{claudeSample(t, sample(0, usageWindow(69, soon), nil))}},
		{"reset in the past", []seed{claudeSample(t, sample(0, usageWindow(90, past), nil))}},
		{"no sample and no reading", nil},
		{
			"older reading under a newer sample",
			[]seed{
				claudeSample(t, sample(0, usageWindow(40, soon), nil)),
				claudeReading(t, wire.LimitsReport{FiveHour: timedWindow(time.Hour, 75, soon)}),
			},
		},
		{
			"newer past reset over an older high number",
			[]seed{
				claudeSample(t, sample(time.Hour, usageWindow(90, soon), nil)),
				claudeReading(t, wire.LimitsReport{FiveHour: timedWindow(0, 10, past)}),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h, fake, _ := queueJudge(t, "claude", "2.1.328", append(tt.seeds, watchedJudge)...)
			awaitJudgeRun(t, h, fake, 1)
		})
	}
}

func TestJudgeStopMark_RaisedMarkStartsTheJudge(t *testing.T) {
	t.Parallel()
	soon := inFuture(time.Hour)
	h, fake, _ := queueJudge(t, "claude", "2.1.328", watchedJudge, claudeSample(t, sample(0, usageWindow(75, soon), nil)))
	waitHeld(t, h, "the 5-hour mark of 70% is reached (75% of the 5-hour window)", soon)

	next := *h.Server.Settings().Load()
	next.JudgeFiveHourStopMark = 80
	h.Server.Settings().Store(&next)

	awaitJudgeRun(t, h, fake, 1)
}

// The hourly limit of one start is used by the first judge, so the second one
// is held by it and by the mark at once.
func TestJudgeStopMark_LaterOfMarkAndHourlyLimitWins(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name      string
		reset     time.Duration
		wantCause string
	}{
		{"mark ends last", 3 * time.Hour, "5-hour mark"},
		{"hourly limit ends last", 10 * time.Minute, "hourly limit"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			reset := inFuture(tt.reset)
			onePerHour := func(_ *runnerfake.Runner, c *server.Config) { c.MaxJudges, c.JudgeStartsPerHour = 1, 1 }
			// The first judge starts below the mark, which then drops under its number.
			h, fake, _ := queueJudges(t, []string{"01", "02"}, "claude", "2.1.328", watchedJudge, onePerHour,
				claudeSample(t, sample(0, usageWindow(60, reset), nil)))
			awaitJudgeRun(t, h, fake, 1)

			next := *h.Server.Settings().Load()
			next.JudgeFiveHourStopMark = 50
			h.Server.Settings().Store(&next)

			var ex wire.Explanation
			var err error
			if !servertest.Poll(10*time.Second, func() bool {
				ex, err = h.Client.Reads.Explain(context.Background(), "proj:epic-a/02")
				return err == nil && strings.HasPrefix(ex.Verdict, wire.VerdictJudgePacePrefix) &&
					strings.Contains(ex.Verdict, tt.wantCause)
			}) {
				t.Fatalf("explain = %+v, %v; want the %s", ex, err, tt.wantCause)
			}
		})
	}
}

func TestJudgeStopMark_UsageOverrideDoesNotLiftIt(t *testing.T) {
	t.Parallel()
	soon := inFuture(time.Hour)
	h, _, _ := queueJudge(t, "claude", "2.1.328", claudeSample(t, sample(0, usageWindow(99, soon), nil)))

	res, err := h.Client.Admin.UsageOverride(context.Background(), "claude")
	if err != nil || res.Refused {
		t.Fatalf("override = %+v, %v; want the usage stop lifted", res, err)
	}

	waitHeld(t, h, "the 5-hour mark of 70% is reached (99% of the 5-hour window)", soon)
}

func TestJudgeStopMark_Codex(t *testing.T) {
	t.Parallel()
	later := inFuture(48 * time.Hour)
	const weekly = "the weekly mark of 80% is reached (85% of the weekly window)"
	named := usageWindow(85, later)
	named.Name = "3-day"
	tests := []struct {
		name  string
		seeds []seed
		cause string
	}{
		{"weekly reading", []seed{codexWeeklyReading(t, timedWindow(0, 85, later))}, weekly},
		{
			"newer reading over an older sample",
			[]seed{
				codexSample(t, sample(time.Hour, nil, usageWindow(26, later))),
				codexWeeklyReading(t, timedWindow(0, 85, later)),
			},
			weekly,
		},
		{
			"sample window keeps its name",
			[]seed{codexSample(t, sample(0, nil, named))},
			"the weekly mark of 80% is reached (85% of the 3-day window)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, login := withCodexLogin(t, true)
			h, _, _ := queueJudge(t, "codex", "unknown", append(tt.seeds, login)...)
			waitHeld(t, h, tt.cause, later)
		})
	}
}

func TestJudgeStopMark_ClaudeMarksDoNotHoldCodex(t *testing.T) {
	t.Parallel()
	soon := inFuture(time.Hour)
	_, login := withCodexLogin(t, true)
	h, fake, _ := queueJudge(t, "codex", "unknown", watchedJudge, login,
		claudeSample(t, sample(0, usageWindow(90, soon), usageWindow(90, soon))))
	awaitJudgeRun(t, h, fake, 1)
}
