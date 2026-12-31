package catalog

import (
	"slices"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/spec/spendhistory"
	"github.com/elentok/gx/testutil/gxfixture/spendlimitseed"
)

func init() {
	sc, _ := SpendLimitScenario(spendlimitseed.Shapes[0])
	Scenarios["spend-limit"] = sc
	Scenarios["spend-history"] = spendhistory.Scenario()
}

// SpendLimitScenario is a gateway machine with one unqueued epic. The server
// reads the shape's text once at start, so the stored limit is "just now".
func SpendLimitScenario(shape string) (spec.Scenario, bool) {
	if !slices.Contains(spendlimitseed.Shapes, shape) {
		return spec.Scenario{}, false
	}
	if shape == spendlimitseed.RefusedShape {
		return refusedSpendLimit(), true
	}
	sc := spec.Scenario{
		Epics: []epic{{Project: project, Name: "ready-epic", Tickets: []ticket{
			{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}},
			{ID: "02", Slug: "second", Opts: servertest.TicketOpts{BlockedBy: []string{"01"}}},
		}}},
		SpendLimit: true,
		Steps:      [][]string{{"usage", "refresh"}},
	}
	// history can stop and start the server on the same state.
	sc.Migrate, sc.ServerStops = shape == spendlimitseed.HistoryShape, shape == spendlimitseed.HistoryShape
	// Shapes with Claude or Codex records import them through the real startup fill.
	if spendlimitseed.HasRecords(shape) {
		sc.PendingMigrations, sc.ClaudePoll = []string{"spend-store-import"}, true
	}
	return sc, true
}

// refusedSpendLimit has a refused Claude session and a ticket waiting on the
// hold. The queue and the readings come from RefusedPostStart, not Queue or
// Steps, because their order matters.
func refusedSpendLimit() spec.Scenario {
	return spec.Scenario{
		Epics: []epic{
			{Project: project, Name: "limited-epic", Tickets: []ticket{{ID: "01", Slug: "limited", Opts: servertest.TicketOpts{}}}},
			{Project: project, Name: "waiting-epic", Tickets: []ticket{{ID: "01", Slug: "waiting", Opts: servertest.TicketOpts{}}}},
		},
		ProjectExtra:   map[string]string{project: `,"max-agents":1`},
		Behaviour:      map[string]string{project + ":limited-epic/01": agentfake.BehaviourRateLimit},
		RateLimitReset: "6h",
		SpendLimit:     true,
		PostStart:      spendlimitseed.RefusedPostStart,
	}
}
