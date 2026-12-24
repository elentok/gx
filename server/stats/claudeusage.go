package stats

import (
	"sort"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/wire/claudeusage"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tokenledger"
)

func amountOf(b tokenledger.ClaudeBucket) claudeusage.Amount {
	return claudeusage.Amount{Input: b.Input, CacheWrite: b.CacheWrite, CacheRead: b.CacheRead, Output: b.Output, Dollars: b.Dollars}
}

// buildClaudeUsage projects the persisted days onto the Stats window. Only
// All projects (project "") includes unassigned usage.
func buildClaudeUsage(days []tokenledger.ClaudeDay, win limits.StatsWindow, project string) (claudeusage.Usage, error) {
	out := claudeusage.Usage{Days: []claudeusage.Day{}}
	if len(win.Days) == 0 {
		return out, nil
	}
	byDay := map[string]tokenledger.ClaudeDay{}
	for _, d := range days {
		byDay[d.Day] = d
	}
	for _, label := range win.Labels() {
		d, ok := byDay[label]
		cov := d.Coverage
		if !ok {
			cov = claudeusage.CoverageUnavailable
		}
		out.Days = append(out.Days, claudeusage.Day{Day: label, Coverage: cov, Groups: claudeGroups(d.Buckets, project)})
	}
	return out, nil
}

func claudeGroups(buckets []tokenledger.ClaudeBucket, project string) []claudeusage.UsageGroup {
	groups := map[string]*claudeusage.UsageGroup{}
	reasons := map[string]*claudeusage.OtherReason{}
	for _, b := range buckets {
		if project != "" && b.Project != project {
			continue
		}
		g := groups[b.Group]
		if g == nil {
			g = &claudeusage.UsageGroup{Group: b.Group}
			groups[b.Group] = g
		}
		g.Add(amountOf(b))
		if b.Group != tokenledger.GroupOther || b.Reason == "" {
			continue
		}
		r := reasons[b.Reason]
		if r == nil {
			r = &claudeusage.OtherReason{Reason: b.Reason}
			reasons[b.Reason] = r
		}
		r.Add(amountOf(b))
	}
	out := []claudeusage.UsageGroup{}
	for _, g := range groups {
		if g.Group == tokenledger.GroupOther {
			for _, r := range reasons {
				g.Reasons = append(g.Reasons, *r)
			}
			sort.Slice(g.Reasons, func(i, j int) bool { return g.Reasons[i].Reason < g.Reasons[j].Reason })
		}
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Group < out[j].Group })
	return out
}

// claudeDaysOf groups sums by day. Every day of cov is listed, also one with a
// stored coverage row and no record. A day's coverage is its stored state, else
// observed when it holds records, else unavailable.
func claudeDaysOf(sums []spendstore.DaySum, cov map[string]string) []tokenledger.ClaudeDay {
	at := map[string]int{}
	var out []tokenledger.ClaudeDay
	day := func(d string) int {
		i, ok := at[d]
		if !ok {
			i = len(out)
			at[d] = i
			out = append(out, tokenledger.ClaudeDay{Day: d, Coverage: cov[d]})
		}
		return i
	}
	for _, s := range sums {
		i := day(s.Day)
		out[i].Buckets = append(out[i].Buckets, tokenledger.ClaudeBucket{
			Project: s.Project, Group: s.Group, Reason: s.Reason,
			Input: s.Input, CacheWrite: s.CacheWrite, CacheRead: s.CacheRead, Output: s.Output, Dollars: s.Dollars,
		})
	}
	for d := range cov {
		day(d)
	}
	return out
}
