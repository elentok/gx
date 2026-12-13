package stats

import (
	"path/filepath"
	"slices"
	"sort"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/spendstore"
)

var tokenSpendHarnesses = []string{spendstore.HarnessClaude, spendstore.HarnessCodex}

// harnessSums is one harness's stored sums and coverage for the window.
type harnessSums struct {
	sums     []spendstore.DaySum
	coverage map[string]string
}

// readTokenSpend reads the Tokens and Spend (est.) cards from spend.db.
func (s *Stats) readTokenSpend(win limits.StatsWindow, project string) (wire.StatsTokenSpend, error) {
	labels := win.Labels()
	if len(labels) == 0 {
		return buildTokenSpend(labels, nil, project), nil
	}
	st, err := spendstore.Open(filepath.Join(s.StateDir, spendstore.FileName))
	if err != nil {
		return wire.StatsTokenSpend{}, err
	}
	defer st.Close()
	from, to := slices.Min(labels), slices.Max(labels)
	in := map[string]harnessSums{}
	for _, h := range tokenSpendHarnesses {
		var hs harnessSums
		if hs.sums, err = st.SumDays(h, from, to); err != nil {
			return wire.StatsTokenSpend{}, err
		}
		stored, err := st.Coverages(h, from, to)
		if err != nil {
			return wire.StatsTokenSpend{}, err
		}
		hs.coverage = spendstore.ClaudeCoverage(stored, hs.sums)
		in[h] = hs
	}
	return buildTokenSpend(labels, in, project), nil
}

// buildTokenSpend sums the records of the picked project (every record for All
// projects). Coverage ignores the project: it describes the harness's day.
func buildTokenSpend(labels []string, in map[string]harnessSums, project string) wire.StatsTokenSpend {
	out := wire.StatsTokenSpend{Days: make([]wire.StatsTokenSpendDay, len(labels)), Groups: []wire.StatsCostGroup{}}
	at := map[string]int{}
	for i, l := range labels {
		at[l] = i
	}
	cov := func(h, day string) string {
		if c, ok := in[h].coverage[day]; ok {
			return c
		}
		return spendstore.CoverageUnavailable
	}
	for i, day := range labels {
		d := wire.StatsTokenSpendDay{Claude: cov(spendstore.HarnessClaude, day), Codex: cov(spendstore.HarnessCodex, day)}
		d.NoBar = d.Claude == spendstore.CoverageUnavailable && d.Codex == spendstore.CoverageUnavailable
		if !d.NoBar {
			if d.Claude != spendstore.CoverageObserved {
				d.Incomplete = append(d.Incomplete, spendstore.HarnessClaude)
			}
			if d.Codex != spendstore.CoverageObserved {
				d.Incomplete = append(d.Incomplete, spendstore.HarnessCodex)
			}
		}
		out.Days[i] = d
	}

	groups := map[string]*wire.StatsCostGroup{}
	var unassigned wire.StatsHarnessAmount
	for _, h := range tokenSpendHarnesses {
		for _, sum := range in[h].sums {
			i, ok := at[sum.Day]
			if !ok {
				continue
			}
			tokens := sum.Input + sum.Output + sum.CacheRead + sum.CacheWrite
			if project != "" && sum.Project == "" {
				unassigned.Tokens += tokens
				unassigned.Dollars += sum.Dollars
			}
			if project != "" && sum.Project != project {
				continue
			}
			g := groups[sum.Group]
			if g == nil {
				g = &wire.StatsCostGroup{
					Group:   sum.Group,
					Tokens:  make([]wire.StatsAmount, len(labels)),
					Spend:   make([]wire.StatsAmount, len(labels)),
					Harness: make([]map[string]wire.StatsHarnessAmount, len(labels)),
				}
				for j := range g.Harness {
					g.Harness[j] = map[string]wire.StatsHarnessAmount{}
				}
				groups[sum.Group] = g
			}
			g.Tokens[i].Value += float64(tokens)
			g.Spend[i].Value += sum.Dollars
			ha := g.Harness[i][h]
			ha.Tokens += tokens
			ha.Dollars += sum.Dollars
			g.Harness[i][h] = ha
		}
	}
	for _, g := range groups {
		if groupHasSpend(*g) {
			out.Groups = append(out.Groups, *g)
		}
	}
	sort.Slice(out.Groups, func(i, j int) bool { return out.Groups[i].Group < out.Groups[j].Group })
	if project != "" {
		out.Unassigned = &unassigned
	}
	return out
}

func groupHasSpend(g wire.StatsCostGroup) bool {
	for i := range g.Tokens {
		if g.Tokens[i].Value != 0 || g.Spend[i].Value != 0 {
			return true
		}
	}
	return false
}
