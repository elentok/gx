package limitseed

import (
	"maps"
	"slices"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/skills"
	"github.com/elentok/gx/testutil/spendseed"
	"github.com/elentok/gx/tokenledger"
)

// SpendSpeedShapes are the spend-page shapes of the timing command: a full-size
// machine (see spendseed.Full) and a small one for tests. They are kept out of
// SpendPageShapes so the page's own tests do not build the full seed.
var SpendSpeedShapes = []string{"speed", "speed-small"}

// speedSeedValue is the seed number of the speed shapes: a fixed machine.
const speedSeedValue = 13

// spendSpeedSeed is the base readings plus a generated machine, which the
// startup fill reads into the spend store.
func spendSpeedSeed(shape string) func(now time.Time) Seed {
	return func(now time.Time) Seed {
		samples := spendPageSamples(now)
		cfg := spendseed.Full(speedSeedValue, now)
		if shape == "speed-small" {
			cfg = spendseed.Small(speedSeedValue, now)
		}
		return Seed{Samples: samples, Report: claudeReport(samples), Spend: &cfg}
	}
}

// SpendGapDays are the days (counted back from today) the gaps shape makes
// each kind of day on. The Claude seed's days depend on the weekday, so these
// are found by what is free.
type SpendGapDays struct {
	// Unavailable has no Claude data. Partial holds a response without a request
	// ID, so it is flagged and keeps its bars. Gone (yesterday) holds the
	// old-file record with no time. CodexPartial..0 are the days of the
	// unreadable Codex rollout, and CodexZero (before them) is observed with no
	// Codex spend.
	Unavailable, Partial, Gone, CodexPartial, CodexZero int
}

// GapDays places the gaps shape's days inside the Claude weekly window.
func GapDays(now time.Time) SpendGapDays {
	d := ClaudeDaysAt(now)
	var free, used []int
	for ago := 2; ago <= 6; ago++ {
		if d.hasUsage(ago) {
			used = append(used, ago)
		} else {
			free = append(free, ago)
		}
	}
	g := SpendGapDays{Unavailable: free[0], Gone: 1, CodexPartial: 3, CodexZero: 4}
	if len(used) > 0 {
		g.Partial = used[0]
	} else {
		g.Partial = free[1]
	}
	return g
}

// gapsSeed is the gaps shape: see SpendGapDays. The Claude weekly window
// resets in an hour, so it reaches back a whole week. The Codex 5-hour window
// opened a few minutes ago, before any Codex spend: no data at all.
func gapsSeed(now time.Time) Seed {
	samples := spendPageSamples(now)
	seed := pageSeed(now, samples)
	g := GapDays(now)
	resetWeek := now.Add(time.Hour)
	samples[wire.LimitIDClaudeWeekly] = []wire.LimitSample{
		sample(wire.LimitIDClaudeWeekly, 30, resetWeek, now.Add(-90*time.Minute)),
		sample(wire.LimitIDClaudeWeekly, 44, resetWeek, now.Add(-time.Minute)),
	}
	reset := now.Add(290 * time.Minute)
	samples[wire.LimitIDCodex5h] = []wire.LimitSample{
		sample(wire.LimitIDCodex5h, 2, reset, now.Add(-3*time.Minute)),
		sample(wire.LimitIDCodex5h, 2, reset, now.Add(-time.Minute)),
	}
	// The Claude seed observes every day but its own unavailable one, so the
	// gaps shape's unavailable day is cut out of the observed intervals.
	unavailable := LocalMidnight(now).AddDate(0, 0, -g.Unavailable)
	observed := seed.Claude.Observed[:0:0]
	for _, iv := range seed.Claude.Observed {
		if !iv.Start.Equal(unavailable) {
			observed = append(observed, iv)
		}
	}
	seed.Claude.Observed = observed
	// The import flags a day partial when a response of it has no request ID:
	// move the seed's one such response to the partial day.
	for _, tr := range seed.Claude.Transcripts {
		for i := range tr.Turns {
			if tr.Turns[i].NoRequest {
				tr.Turns[i].At = claudeAt(now, g.Partial)
			}
		}
	}

	// The unreadable rollout's file name carries its first day.
	named := LocalMidnight(now).AddDate(0, 0, -g.CodexPartial).Format(tokenledger.DayLayout)
	seed.Codex.Rollouts = append(seed.Codex.Rollouts,
		CodexRollout{ID: named + "T08-00-00-00000000-0000-4000-8000-0000000000ff", Unreadable: true},
		// An older readable rollout makes the days before the unreadable one observed.
		CodexRollout{ID: "00000000-0000-4000-8000-0000000000fe", Cwd: "/work/fixture", Model: "gpt-5.1-codex",
			Start: now.AddDate(0, 0, -5), Requests: []CodexRequest{{After: time.Minute, Input: 1_000, Output: 100}}},
	)
	return withReport(seed)
}

// historySeed is the gaps shape plus older windows to step back through: see the
// readings below. Claude weekly has one real older window (it holds the gaps
// shape's days); Claude 5-hour has an early-reset cut and idle time before it.
func historySeed(now time.Time) Seed {
	seed := gapsSeed(now)
	s := seed.Samples
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	h := time.Hour

	// Claude weekly: the current window starts 2 days ago.
	resetWeek := now.Add(5 * 24 * h)
	s[wire.LimitIDClaudeWeekly] = []wire.LimitSample{
		sample(wire.LimitIDClaudeWeekly, 20, ago(48*h), ago(6*24*h)),
		sample(wire.LimitIDClaudeWeekly, 55, ago(48*h), ago(49*h)),
		sample(wire.LimitIDClaudeWeekly, 30, resetWeek, ago(90*time.Minute)),
		sample(wire.LimitIDClaudeWeekly, 44, resetWeek, ago(time.Minute)),
	}

	// Claude 5-hour: A resets at now-9h and drops (Reset early); B's window
	// starts at now-10h, which cuts A there. The base readings follow.
	s[wire.LimitIDClaude5h] = append([]wire.LimitSample{
		sample(wire.LimitIDClaude5h, 10, ago(9*h), ago(13*h)),
		sample(wire.LimitIDClaude5h, 30, ago(9*h), ago(11*h)),
		sample(wire.LimitIDClaude5h, 6, ago(9*h), ago(10*h+30*time.Minute)),
		sample(wire.LimitIDClaude5h, 15, ago(5*h), ago(9*h+30*time.Minute)),
		sample(wire.LimitIDClaude5h, 25, ago(5*h), ago(6*h)),
	}, spendPageSamples(now)[wire.LimitIDClaude5h]...)

	// Codex weekly: an unstarted reading and one with no reset time, both older
	// than the base readings. Neither makes a window.
	received := ago(60 * h)
	s[wire.LimitIDCodexWeekly] = append([]wire.LimitSample{
		{LimitID: wire.LimitIDCodexWeekly, UsedPercentage: 0, ReceivedAt: received.Unix(), ResetsAt: received.Add(7 * 24 * h).Unix()},
		{LimitID: wire.LimitIDCodexWeekly, UsedPercentage: 5, ReceivedAt: ago(55 * h).Unix(), ResetsAt: 0},
	}, s[wire.LimitIDCodexWeekly]...)
	return withReport(seed)
}

// notOpenEdges makes every window expired: the reset times have passed. The
// Codex weekly one is read as unstarted by the test's second step.
func notOpenEdges(samples map[string][]wire.LimitSample, now time.Time) {
	past := func(id string, ago time.Duration, pcts ...float64) {
		reset := now.Add(-ago)
		var out []wire.LimitSample
		for i, p := range pcts {
			out = append(out, sample(id, p, reset, reset.Add(-time.Duration(len(pcts)-i)*10*time.Minute)))
		}
		samples[id] = out
	}
	past(wire.LimitIDClaude5h, time.Hour, 20, 35)
	past(wire.LimitIDClaudeWeekly, 2*time.Hour, 50, 62)
	past(wire.LimitIDCodex5h, 30*time.Minute, 10, 18)
	past(wire.LimitIDCodexWeekly, 3*time.Hour, 25, 31)
}

// spendPageSamples are the readings every spend-page shape builds on: a Claude
// 5-hour window whose first reading is 12%, Claude weekly and Codex weekly. The
// reset times are fixed offsets from now, so the window edges are exact.
func spendPageSamples(now time.Time) map[string][]wire.LimitSample {
	reset5h, resetWeek := now.Add(2*time.Hour), now.Add(3*24*time.Hour)
	return map[string][]wire.LimitSample{
		wire.LimitIDClaude5h: {
			sample(wire.LimitIDClaude5h, 12, reset5h, now.Add(-2*time.Hour)),
			sample(wire.LimitIDClaude5h, 20, reset5h, now.Add(-time.Hour)),
			sample(wire.LimitIDClaude5h, 31, reset5h, now.Add(-time.Minute)),
		},
		wire.LimitIDClaudeWeekly: {
			sample(wire.LimitIDClaudeWeekly, 30, resetWeek, now.Add(-26*time.Hour)),
			sample(wire.LimitIDClaudeWeekly, 44, resetWeek, now.Add(-time.Minute)),
		},
		wire.LimitIDCodexWeekly: {
			sample(wire.LimitIDCodexWeekly, 8, now.Add(4*24*time.Hour), now.Add(-25*time.Hour)),
			sample(wire.LimitIDCodexWeekly, 15, now.Add(4*24*time.Hour), now.Add(-2*time.Minute)),
		},
	}
}

// GoneRequestID is the identity of the old-file record whose transcript is gone.
const GoneRequestID = "req_gone|msg_gone"

// GoneDay is the local day of the gone record: yesterday, inside every Spend
// window's coverage range, and a day the Claude seed holds no usage on.
func GoneDay(now time.Time) string {
	return LocalMidnight(now).AddDate(0, 0, -1).Format(tokenledger.DayLayout)
}

// spendPageOldUsage is the old usage-by-group file: a record in the legacy
// Interactive group whose transcript no longer exists.
func spendPageOldUsage(now time.Time) []tokenledger.Response {
	return []tokenledger.Response{{
		ID: GoneRequestID, Day: GoneDay(now), Project: Project, Group: "Interactive",
		Input: 1_000, CacheWrite: 2_000, CacheRead: 3_000, Output: 400, Dollars: 0.5,
	}}
}

// desktopEdges turns the base readings into the desktop edge cases:
//   - Claude 5-hour: the percent drops with the reset time unchanged (one early
//     reset) and ends at 0%.
//   - Claude weekly: a 26-hour silence (an outage), first reading above the gap
//     threshold (see spendPageSamples).
//   - Codex weekly: an older reading with another reset time, which the
//     current window leaves out (an early reset that moved the reset time).
func desktopEdges(samples map[string][]wire.LimitSample, now time.Time) {
	reset5h := now.Add(2 * time.Hour)
	samples[wire.LimitIDClaude5h] = []wire.LimitSample{
		sample(wire.LimitIDClaude5h, 12, reset5h, now.Add(-2*time.Hour)),
		sample(wire.LimitIDClaude5h, 31, reset5h, now.Add(-90*time.Minute)),
		sample(wire.LimitIDClaude5h, 0, reset5h, now.Add(-time.Minute)),
	}
	codex := samples[wire.LimitIDCodexWeekly]
	moved := sample(wire.LimitIDCodexWeekly, 40, now.Add(24*time.Hour), now.Add(-50*time.Hour))
	samples[wire.LimitIDCodexWeekly] = append([]wire.LimitSample{moved}, codex...)
}

// pageSeed is the data every spend-page shape holds, on the given readings. The
// Claude transcripts are the stats-page ones, so the fill has several groups,
// days and responses to read.
func pageSeed(now time.Time, samples map[string][]wire.LimitSample) Seed {
	return Seed{Samples: samples, Claude: SpendPageClaudeSeed(now), Codex: CodexSeed(now), OldUsage: spendPageOldUsage(now)}
}

// SpendPageClaudeSeed is ClaudeSeed plus one transcript dated today that is not
// late. The seed's own days depend on the weekday and can all fall before the
// Claude weekly window (on a Sunday they do), so this keeps that window's data
// the same on every day.
func SpendPageClaudeSeed(now time.Time) *ClaudeUsage {
	u := ClaudeSeed(now)
	const cwd = "/work/fixture"
	// No ticket exists in this scenario, so the groups come from the opening text alone.
	today := func(session, opening, group string, output int) ClaudeTranscript {
		turn := ClaudeTurn{At: claudeAt(now, 0), ID: session, Model: "claude-sonnet-4-5", Input: 900, CacheWrite: 6_000, CacheRead: 30_000, Output: output}
		return ClaudeTranscript{Session: session, Cwd: cwd, Opening: opening, OpeningCwd: cwd, Project: Project, Group: group, Turns: []ClaudeTurn{turn}}
	}
	u.Transcripts = append(u.Transcripts,
		today("seed-today-design", "/gx-design", tokenledger.GroupDesign, 800),
		today("seed-today-judge", skills.JudgeSignature+"\nsubmit_result tool.", tokenledger.GroupJudge, 600),
	)
	return u
}

// withReport adds the Claude report the readings give.
func withReport(s Seed) Seed {
	s.Report = claudeReport(s.Samples)
	return s
}

// codexOnly drops the Claude windows from the readings.
func codexOnly(samples map[string][]wire.LimitSample) {
	delete(samples, wire.LimitIDClaude5h)
	delete(samples, wire.LimitIDClaudeWeekly)
}

// spendPageShapes builds each shape of the spend-page scenario by name.
var spendPageShapes = map[string]func(now time.Time) Seed{
	"desktop": func(now time.Time) Seed {
		samples := spendPageSamples(now)
		desktopEdges(samples, now)
		seed := withReport(pageSeed(now, samples))
		seed.Store = SessionsStore(now)
		return seed
	},
	// Codex alone, with its 5-hour window in the latest response.
	"codex-5h": func(now time.Time) Seed {
		samples := spendPageSamples(now)
		codexOnly(samples)
		reset := now.Add(90 * time.Minute)
		samples[wire.LimitIDCodex5h] = []wire.LimitSample{
			sample(wire.LimitIDCodex5h, 4, reset, now.Add(-2*time.Hour)),
			sample(wire.LimitIDCodex5h, 9, reset, now.Add(-time.Minute)),
		}
		return pageSeed(now, samples)
	},
	// codex-5h readings exist, but the newest Codex response has only codex-weekly.
	"lost-limit": func(now time.Time) Seed {
		samples := spendPageSamples(now)
		codexOnly(samples)
		reset := now.Add(-time.Hour)
		samples[wire.LimitIDCodex5h] = []wire.LimitSample{
			sample(wire.LimitIDCodex5h, 40, reset, now.Add(-8*time.Hour)),
			sample(wire.LimitIDCodex5h, 55, reset, now.Add(-6*time.Hour)),
		}
		s := pageSeed(now, samples)
		s.Lost = []string{wire.LimitIDCodex5h}
		return s
	},
	"fresh-machine": func(now time.Time) Seed { return pageSeed(now, nil) },
	"fill":          func(now time.Time) Seed { return withReport(pageSeed(now, spendPageSamples(now))) },
	"not-open": func(now time.Time) Seed {
		samples := spendPageSamples(now)
		notOpenEdges(samples, now)
		return withReport(pageSeed(now, samples))
	},
	"gaps":    gapsSeed,
	"history": historySeed,
	// by-step: spend in every step kind (see ByStepStore).
	ByStepShape: byStepSeed,
	// range: the gaps shape's days again. The range tests choose their dates from
	// GapDays: the unavailable, partial and no-time days all sit a week back, and
	// the Codex spend starts 5 days ago, so a range from 30 days ago starts before
	// that first coverage day.
	"range": gapsSeed,
}

// SpendPageShapes are the --shape values of the spend-page scenario.
var SpendPageShapes = slices.Sorted(maps.Keys(spendPageShapes))
