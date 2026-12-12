package migrations

import (
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/rootgroup"
	"github.com/elentok/gx/tokenledger"
)

// Contribution is one day's priced usage of one group in one project. Reason
// is set only for usage counted under Other.
type Contribution struct {
	Day     string
	Group   string
	Reason  rootgroup.Reason
	Project string
	Harness string
	Tokens  int64
	Dollars float64
}

// claudeContributions classifies the Claude days: a response of a uniquely
// established root takes that root's group and project; one with missing or
// conflicting lineage is Other with the lineage reason, in the project all its
// candidate roots agree on, else in none. Group, reason and project are
// decided independently.
func claudeContributions(attr Attributions, days []metrics.SessionDay) []Contribution {
	out := make([]Contribution, 0, len(days))
	for _, d := range days {
		c := Contribution{Day: d.Day, Harness: string(harness.Claude), Tokens: int64(d.Tokens), Dollars: d.Cost}
		if d.Lineage == metrics.LineageRoot {
			at := attr.Of(d.SessionID)
			c.Group, c.Project = at.Group, at.Project
			if c.Group == tokenledger.GroupOther {
				c.Reason = rootgroup.OtherReason(true, at.Evidence)
			}
		} else {
			c.Group, c.Reason = tokenledger.GroupOther, rootgroup.OtherReason(false, rootgroup.Evidence{})
			c.Project = commonProject(attr, d.Roots)
		}
		out = append(out, c)
	}
	return out
}

// commonProject is the project every root names, "" when they differ or none
// is known.
func commonProject(attr Attributions, roots []string) string {
	project := ""
	for i, r := range roots {
		p := attr.Of(r).Project
		if i > 0 && p != project {
			return ""
		}
		project = p
	}
	return project
}
