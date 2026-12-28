package stats

import (
	"slices"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/wire/statspage"
	"github.com/elentok/gx/tokenledger"
)

// Cost sources for one day of the cost charts. A day uses exactly one.
const (
	costSourceLive    = "live"
	costSourceRebuilt = "rebuilt"
	costSourceStamp   = "stamp"
)

// costSourceInput is everything pickCostSource needs. Days are local-day labels
// in tokenledger.DayLayout, oldest first; Design and Impl have one entry per day.
type costSourceInput struct {
	costLedger
	Days         []string
	Design, Impl costSeries
	Project      string // "" is All projects, the only filter that sees "no project"
}

// groupCost is one agent group's day. Harness is empty on stamp days: stamps
// do not record it.
type groupCost struct {
	Tokens, Dollars statspage.StatsAmount
	Harness         map[string]statspage.StatsHarnessAmount
}

// costLedger is the ledger as the stats build reads it: the rows of the
// range's days and the two boundary days. FirstRebuilt and FirstLive are ""
// when the ledger has no rebuilt or live day.
type costLedger struct {
	Rows                    []tokenledger.Row
	FirstRebuilt, FirstLive string
}

// readCostLedger reads the in-memory ledger for the window's days. It never
// reads transcripts.
func (s *Stats) readCostLedger(win limits.StatsWindow) (costLedger, error) {
	labels := win.Labels()
	if len(labels) == 0 {
		return costLedger{}, nil
	}
	var out costLedger
	var err error
	out.Rows, out.FirstRebuilt, out.FirstLive, err = s.Tokens.Range(slices.Min(labels), slices.Max(labels))
	return out, err
}

// statsCostOf turns the picked days into the payload. Partial is set when any
// day is rebuilt or stamp-only.
func statsCostOf(days []dayCost) statspage.StatsCost {
	out := statspage.StatsCost{Sources: make([]string, len(days))}
	for _, g := range costGroups {
		out.Groups = append(out.Groups, statspage.StatsCostGroup{
			Group:   g,
			Tokens:  make([]statspage.StatsAmount, len(days)),
			Spend:   make([]statspage.StatsAmount, len(days)),
			Harness: make([]map[string]statspage.StatsHarnessAmount, len(days)),
		})
	}
	for i, d := range days {
		out.Sources[i] = d.Source
		out.Partial = out.Partial || d.Source != costSourceLive
		for gi, g := range costGroups {
			c := d.Groups[g]
			out.Groups[gi].Tokens[i], out.Groups[gi].Spend[i] = c.Tokens, c.Dollars
			out.Groups[gi].Harness[i] = c.Harness
			if c.Harness == nil {
				out.Groups[gi].Harness[i] = map[string]statspage.StatsHarnessAmount{}
			}
		}
	}
	return out
}

// dayCost is one day of the cost charts, from a single source.
type dayCost struct {
	Source string
	Groups map[string]groupCost
}

var costGroups = []string{
	tokenledger.GroupQueue, tokenledger.GroupDesign, tokenledger.GroupTriage, tokenledger.GroupJudge, tokenledger.GroupOneOff, tokenledger.GroupOther,
}

// pickCostSource picks one source per day: live rows from the first live day,
// rebuilt rows from the first rebuilt day up to the first live day, ticket
// stamps otherwise. Inside the live and rebuilt ranges a day without rows is a
// zero, never no-data. Day labels compare as strings (ISO dates).
func pickCostSource(in costSourceInput) []dayCost {
	byDay := map[string][]tokenledger.Row{}
	for _, r := range in.Rows {
		if in.Project == "" || r.Project == in.Project {
			byDay[r.Day] = append(byDay[r.Day], r)
		}
	}
	designTokens, designSpend := in.Design.amounts()
	implTokens, implSpend := in.Impl.amounts()

	out := make([]dayCost, len(in.Days))
	for i, day := range in.Days {
		d := dayCost{Groups: map[string]groupCost{}}
		switch {
		case in.FirstLive != "" && day >= in.FirstLive:
			d.Source = costSourceLive
		case in.FirstRebuilt != "" && day >= in.FirstRebuilt:
			d.Source = costSourceRebuilt
		default:
			d.Source = costSourceStamp
		}
		if d.Source == costSourceStamp {
			for _, g := range costGroups {
				d.Groups[g] = groupCost{}
			}
			d.Groups[tokenledger.GroupDesign] = groupCost{Tokens: designTokens[i], Dollars: designSpend[i]}
			d.Groups[tokenledger.GroupQueue] = groupCost{Tokens: implTokens[i], Dollars: implSpend[i]}
		} else {
			d.Groups = ledgerGroups(byDay[day])
		}
		out[i] = d
	}
	return out
}

// ledgerGroups sums one day's rows per group, with every group present.
func ledgerGroups(rows []tokenledger.Row) map[string]groupCost {
	groups := make(map[string]groupCost, len(costGroups))
	for _, g := range costGroups {
		groups[g] = groupCost{Harness: map[string]statspage.StatsHarnessAmount{}}
	}
	for _, r := range rows {
		g, ok := groups[r.Group]
		if !ok {
			g, r.Group = groups[tokenledger.GroupOther], tokenledger.GroupOther
		}
		g.Tokens.Value += float64(r.Tokens)
		g.Dollars.Value += r.Dollars
		h := g.Harness[r.Harness]
		h.Tokens += r.Tokens
		h.Dollars += r.Dollars
		g.Harness[r.Harness] = h
		groups[r.Group] = g
	}
	return groups
}
