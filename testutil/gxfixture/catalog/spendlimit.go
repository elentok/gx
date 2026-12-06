package catalog

import (
	"slices"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/spendlimitseed"
)

func init() {
	sc, _ := SpendLimitScenario(spendlimitseed.Shapes[0])
	Scenarios["spend-limit"] = sc
}

// SpendLimitScenario is a gateway machine with one unqueued epic. The server
// reads the shape's text once at start, so the stored limit is "just now".
func SpendLimitScenario(shape string) (spec.Scenario, bool) {
	if !slices.Contains(spendlimitseed.Shapes, shape) {
		return spec.Scenario{}, false
	}
	return spec.Scenario{
		Epics: []epic{{Project: project, Name: "ready-epic", Tickets: []ticket{
			{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}},
			{ID: "02", Slug: "second", Opts: servertest.TicketOpts{BlockedBy: []string{"01"}}},
		}}},
		SpendLimit: true,
		Steps:      [][]string{{"usage", "refresh"}},
	}, true
}
