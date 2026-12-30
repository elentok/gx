// Package sessioncost is the average cost per session of the Spend page read.
package sessioncost

import (
	"maps"
	"path/filepath"
	"slices"
	"time"

	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/spendcollect"
	"github.com/elentok/gx/spendstore"
)

// defaultDays is the length of the range when From and To are not both set.
const defaultDays = 30

// Read is the average cost per session of each harness over from..to, else the
// defaultDays ending today, with the warnings of the range. A set group keeps
// only that Agent group. The caller has already refused a range the page cannot
// draw.
func Read(stateDir, group, from, to string, now time.Time) ([]statsspend.SessionCost, error) {
	if from == "" || to == "" {
		from, to = now.AddDate(0, 0, 1-defaultDays).Format(time.DateOnly), now.Format(time.DateOnly)
	}
	last, err := time.Parse(time.DateOnly, to)
	if err != nil {
		return nil, err
	}
	st, err := spendstore.Open(filepath.Join(stateDir, spendstore.FileName))
	if err != nil {
		return nil, err
	}
	defer st.Close()
	cov, err := spendcollect.Coverage(st, from, to)
	if err != nil {
		return nil, err
	}
	// An unreadable file must not take the Spend page down; the hourly check
	// logs it.
	stored, _ := loadState(stateDir)

	// The latest average reaches one day before To, even out of a one-day range.
	latestFrom := last.AddDate(0, 0, 1-recentDays).Format(time.DateOnly)
	var out []statsspend.SessionCost
	for _, h := range []struct{ name, key string }{{"Claude", spendstore.HarnessClaude}, {"Codex", spendstore.HarnessCodex}} {
		sessions, err := st.SessionsByStart(h.key, min(from, latestFrom), to)
		if err != nil {
			return nil, err
		}
		warnings := map[string][]statsspend.SessionCostWarning{}
		for _, w := range stored.Warnings {
			if w.Harness == h.key && w.Day >= from && w.Day <= to && (group == "" || w.Group == group) {
				warnings[w.Group] = append(warnings[w.Group], statsspend.SessionCostWarning{Day: w.Day, RecentMean: w.RecentMean, BaseMean: w.BaseMean})
			}
		}
		cost := statsspend.SessionCost{Harness: h.name, Days: []statsspend.SessionCostCoverage{}, Groups: groupsOf(sessions, warnings, group, from, latestFrom)}
		for _, c := range cov {
			state := c.Claude
			if h.key == spendstore.HarnessCodex {
				state = c.Codex
			}
			cost.Days = append(cost.Days, statsspend.SessionCostCoverage{Day: c.Day, Coverage: state})
		}
		out = append(out, cost)
	}
	return out, nil
}

type sum struct {
	dollars float64
	n       int
}

func (s *sum) add(dollars float64) {
	s.dollars += dollars
	s.n++
}

func (s sum) average() float64 { return s.dollars / float64(s.n) }

type groupSums struct {
	days   map[string]*sum
	latest sum
}

// groupsOf averages the sessions per group. A group is listed only when it has
// a warning, or a session that started on or after from.
func groupsOf(sessions []spendstore.SessionStart, warnings map[string][]statsspend.SessionCostWarning, group, from, latestFrom string) []statsspend.SessionCostGroup {
	groups := map[string]*groupSums{}
	of := func(name string) *groupSums {
		if groups[name] == nil {
			groups[name] = &groupSums{days: map[string]*sum{}}
		}
		return groups[name]
	}
	for name := range warnings {
		of(name)
	}
	for _, s := range sessions {
		if group != "" && s.Group != group {
			continue
		}
		g := of(s.Group)
		if s.Day >= latestFrom {
			g.latest.add(s.Dollars)
		}
		if s.Day < from {
			continue
		}
		if g.days[s.Day] == nil {
			g.days[s.Day] = &sum{}
		}
		g.days[s.Day].add(s.Dollars)
	}

	out := []statsspend.SessionCostGroup{}
	for _, name := range slices.Sorted(maps.Keys(groups)) {
		g := groups[name]
		if len(g.days) == 0 && len(warnings[name]) == 0 {
			continue
		}
		wg := statsspend.SessionCostGroup{Group: name, Days: []statsspend.SessionCostDay{}, Warnings: warnings[name]}
		for _, day := range slices.Sorted(maps.Keys(g.days)) {
			wg.Days = append(wg.Days, statsspend.SessionCostDay{Day: day, Average: g.days[day].average(), Sessions: g.days[day].n})
		}
		if g.latest.n > 0 {
			latest := g.latest.average()
			wg.Latest = &latest
		}
		out = append(out, wg)
	}
	return out
}
