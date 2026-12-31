package stats

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/wire/claudeusage"
	"github.com/elentok/gx/server/wire/statspage"
	"github.com/elentok/gx/spendstore"
)

var tokenSpendHarnesses = []string{spendstore.HarnessClaude, spendstore.HarnessCodex}

// harnessSums is one harness's stored sums and coverage for the window.
type harnessSums struct {
	sums     []spendstore.DaySum
	models   []spendstore.ModelDaySum
	coverage map[string]string
}

// spendRead is one read of spend.db for a Stats request. The Tokens card and
// the Claude usage block both build from it, so they cannot use different days.
type spendRead struct {
	from, to  string
	byHarness map[string]harnessSums
}

// readSpend reads every harness's sums and coverage for the window's days.
func readSpend(stateDir string, win limits.StatsWindow) (spendRead, error) {
	labels := win.Labels()
	if len(labels) == 0 {
		return spendRead{}, nil
	}
	st, err := spendstore.Open(filepath.Join(stateDir, spendstore.FileName))
	if err != nil {
		return spendRead{}, err
	}
	defer st.Close()
	out := spendRead{from: slices.Min(labels), to: slices.Max(labels), byHarness: map[string]harnessSums{}}
	for _, h := range tokenSpendHarnesses {
		var hs harnessSums
		if hs.sums, err = st.SumDays(h, out.from, out.to); err != nil {
			return spendRead{}, err
		}
		if hs.models, err = st.SumModelDays(h, out.from, out.to); err != nil {
			return spendRead{}, err
		}
		stored, err := st.Coverages(h, out.from, out.to)
		if err != nil {
			return spendRead{}, err
		}
		hs.coverage = spendstore.ClaudeCoverage(stored, hs.sums)
		out.byHarness[h] = hs
	}
	return out, nil
}

// readTokenSpend reads spend.db once and builds the Tokens and Spend (est.)
// cards from it. The read is returned for the Claude usage block.
func (s *Stats) readTokenSpend(win limits.StatsWindow, project string) (statspage.StatsTokenSpend, spendRead, error) {
	sp, err := readSpend(s.StateDir, win)
	if err != nil {
		return statspage.StatsTokenSpend{}, spendRead{}, err
	}
	return buildTokenSpend(win.Labels(), sp.byHarness, project), sp, nil
}

// claudeUsage builds the Claude usage block from the stored Claude days. It
// refuses a window whose span is not the one read.
func (r spendRead) claudeUsage(win limits.StatsWindow, project string) (claudeusage.Usage, error) {
	labels := win.Labels()
	if len(labels) > 0 && (slices.Min(labels) != r.from || slices.Max(labels) != r.to) {
		return claudeusage.Usage{}, fmt.Errorf("spend read %s..%s does not cover the window %s..%s", r.from, r.to, slices.Min(labels), slices.Max(labels))
	}
	hs := r.byHarness[spendstore.HarnessClaude]
	return buildClaudeUsage(claudeDaysOf(hs.sums, hs.coverage), win, project)
}

// buildTokenSpend sums the records of the picked project (every record for All
// projects). Coverage ignores the project: it describes the harness's day.
func buildTokenSpend(labels []string, in map[string]harnessSums, project string) statspage.StatsTokenSpend {
	out := statspage.StatsTokenSpend{Days: make([]statspage.StatsTokenSpendDay, len(labels)), Groups: []statspage.StatsCostGroup{}}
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
		d := statspage.StatsTokenSpendDay{Claude: cov(spendstore.HarnessClaude, day), Codex: cov(spendstore.HarnessCodex, day)}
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

	groups := map[string]*statspage.StatsCostGroup{}
	var unassigned statspage.StatsHarnessAmount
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
				g = &statspage.StatsCostGroup{
					Group:   sum.Group,
					Tokens:  make([]statspage.StatsAmount, len(labels)),
					Spend:   make([]statspage.StatsAmount, len(labels)),
					Harness: make([]map[string]statspage.StatsHarnessAmount, len(labels)),
				}
				for j := range g.Harness {
					g.Harness[j] = map[string]statspage.StatsHarnessAmount{}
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
		for _, m := range in[h].models {
			i, ok := at[m.Day]
			if !ok || (project != "" && m.Project != project) {
				continue
			}
			d := &out.Days[i]
			if d.Models == nil {
				d.Models = map[string]map[string]float64{}
			}
			if d.Models[h] == nil {
				d.Models[h] = map[string]float64{}
			}
			d.Models[h][m.Model] += m.Dollars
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

func groupHasSpend(g statspage.StatsCostGroup) bool {
	for i := range g.Tokens {
		if g.Tokens[i].Value != 0 || g.Spend[i].Value != 0 {
			return true
		}
	}
	return false
}
