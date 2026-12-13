package limitseed

import (
	"fmt"
	"time"

	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tokenledger"
)

// StoreSeed is records and coverage written straight into spend.db through the
// store, for the Tokens and Spend (est.) cards.
type StoreSeed struct {
	Records  []spendstore.Record
	Coverage []StoreCoverage
}

// StoreCoverage is the stored coverage of one harness on one local day.
type StoreCoverage struct{ Harness, Day, State string }

// Write puts the seed into st.
func (s StoreSeed) Write(st *spendstore.Store) error {
	for _, r := range s.Records {
		if err := st.Upsert(r); err != nil {
			return err
		}
	}
	for _, c := range s.Coverage {
		if err := st.SetCoverage(c.Harness, c.Day, c.State); err != nil {
			return err
		}
	}
	return nil
}

// CodexStatsDays are the days (counted back from today) the Codex records of the
// live shape sit on. They are the Claude seed's days, so a day has a bar from
// both harnesses, one harness or none: Unavailable has neither (no bar).
type CodexStatsDays struct {
	// NoProject (Chat) has a Codex session with no project.
	NoProject int
	// Checkout and Worktree (Queue) hold two sessions of the one project, one in
	// the checkout and one in a worktree of it.
	Checkout int
	// Partial has a Codex record and partial Codex coverage; Claude is observed.
	Partial int
	// ClaudeGap has observed Codex coverage on the day Claude has a gap.
	ClaudeGap int
	// NoBar has no data from either harness: the Claude seed does not observe it,
	// and it is before Codex's first coverage day.
	NoBar int
}

// CodexStatsDaysAt places the days relative to now.
func CodexStatsDaysAt(now time.Time) CodexStatsDays {
	d := ClaudeDaysAt(now)
	return CodexStatsDays{NoProject: d.Sunday, Checkout: d.Monday, Partial: d.Saturday, ClaudeGap: d.Interrupted, NoBar: d.Interrupted + 3}
}

// CodexStatsSeed is the live shape's Codex spend in spend.db: a session with no
// project, a checkout and a worktree session of Project, a day with partial
// Codex coverage and a day observed for Codex only.
func CodexStatsSeed(now time.Time) *StoreSeed {
	d := CodexStatsDaysAt(now)
	day := func(ago int) string { return LocalMidnight(now).AddDate(0, 0, -ago).Format(time.DateOnly) }
	rec := func(root string, ago int, project, cwd, group string, input, output int64, dollars float64) spendstore.Record {
		return spendstore.Record{
			ID: fmt.Sprintf("%s#%d", root, input+output), Harness: spendstore.HarnessCodex,
			At: claudeAt(now, ago), Day: day(ago), Root: root, Project: project, Cwd: cwd, Group: group,
			Model: "gpt-5.1-codex", Input: input, Output: output, Dollars: dollars,
		}
	}
	s := &StoreSeed{Records: []spendstore.Record{
		rec("cx-none", d.NoProject, "", "/home/none", "Chat", 40_000, 2_000, 1.25),
		rec("cx-checkout", d.Checkout, Project, "/work/fixture", "Queue", 30_000, 1_000, 0.75),
		rec("cx-worktree", d.Checkout, Project, "/work/fixture/.worktrees/item-1", "Queue", 20_000, 500, 0.5),
		rec("cx-partial", d.Partial, Project, "/work/fixture", "Chat", 10_000, 500, 0.25),
	}}
	// The Codex fill stores every day from its first coverage day to today, so
	// this one row sets where Codex observation starts.
	s.Coverage = append(s.Coverage,
		StoreCoverage{spendstore.HarnessCodex, day(d.ClaudeGap), spendstore.CoverageObserved})
	return s
}

// withoutDay cuts the observed interval that starts on the day: its coverage is
// then unavailable. With the day before Codex's first coverage day, no harness
// has data and the day has no bar.
func withoutDay(observed []tokenledger.Interval, start time.Time) []tokenledger.Interval {
	out := observed[:0:0]
	for _, iv := range observed {
		if !iv.Start.Equal(start) {
			out = append(out, iv)
		}
	}
	return out
}

// CodexStatsRollouts is the one unreadable rollout that makes the Partial day
// partial for Codex: the fill derives partial days from files, not from the store.
func CodexStatsRollouts(now time.Time) *CodexUsage {
	d := CodexStatsDaysAt(now)
	at := LocalMidnight(now).AddDate(0, 0, -d.Partial)
	return &CodexUsage{Rollouts: []CodexRollout{{
		ID: at.Format(tokenledger.DayLayout) + "T08-00-00-00000000-0000-4000-8000-0000000000ee", Unreadable: true,
		ModTime: at.Add(10 * time.Hour),
	}}}
}
