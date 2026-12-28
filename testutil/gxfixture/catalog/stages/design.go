package stages

import (
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
)

// The Design the Slice variants of the pr-flow epic belong to.
const (
	prDesign = "search"
	prSlice2 = "ticket-search-ui"
)

// WithPRDesign keeps three of the pr-flow epic's tickets and makes it Slice 1 of
// 2 of a Design, so its page has "Open design" and "Slice 1 of 2".
func WithPRDesign(sc spec.Scenario) spec.Scenario {
	sc.Epics[0].Tickets = sc.Epics[0].Tickets[:3]
	p := sc.Epics[0].Project
	design := p + ":" + prDesign
	sc.Epics = append(sc.Epics,
		spec.Epic{Project: p, Name: prDesign},
		spec.Epic{Project: p, Name: prSlice2, Tickets: []spec.Ticket{{ID: "01", Slug: "step-1"}}})
	sc.DesignSteps = map[string]string{design: string(tickets.StepBranch)}
	sc.EpicMeta[design] = "status: open\nkind: map\nslices:\n" +
		"  - epic: " + spec.PRFlowEpic + "\n    branch: " + spec.PRFlowEpic + "\n    title: Index\n" +
		"  - epic: " + prSlice2 + "\n    branch: " + prSlice2 + "\n    title: Search box\n"
	sc.EpicMeta[p+":"+prSlice2] = "status: open\nblocked_by: [" + spec.PRFlowEpic + "]\n"
	return sc
}
