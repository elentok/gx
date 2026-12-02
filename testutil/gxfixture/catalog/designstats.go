package catalog

import (
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

func init() {
	Scenarios["design-stats"] = designStatsScenario()
}

const statsAlphaSaved = `design_gx_version: v1.2.3
design_step_stats:
  spec: {seconds: 100, cost: 1, tokens: 10000}
  claim_check: {seconds: 20, cost: 0.5, tokens: 5000}
  review: {seconds: 30, cost: 1.5, tokens: 15000}
  ticket_writing: {seconds: 50, cost: 3, tokens: 30000}
design_writer_stats:
  - {writer: 1, tickets: 1, seconds: 40, cost: 2, peak_context: 90000, tool_calls: 30}
  - {writer: 2, tickets: 1, seconds: 20, cost: 1, peak_context: 50000, tool_calls: 10}
design_faults: {failed_writers: 1, restarted_writers: 1, refused_hand_ins: 0, spec_redrafts: 1, review_findings: 3, scope_findings: 1, wrong_claims: 2}
`

// statsBetaSaved has no claim check.
const statsBetaSaved = `design_gx_version: v1.2.4
design_step_stats:
  spec: {seconds: 60, cost: 2, tokens: 20000}
  review: {seconds: 40, cost: 1, tokens: 8000}
  ticket_writing: {seconds: 80, cost: 3, tokens: 25000}
design_writer_stats:
  - {writer: 1, tickets: 3, seconds: 80, cost: 3, peak_context: 70000, tool_calls: 20}
design_faults: {failed_writers: 0, restarted_writers: 0, wrong_claims: 0}
`

// statsGammaSaved leaves most values absent: no gx version, no writers, and a
// single step with no time.
const statsGammaSaved = `design_step_stats:
  spec: {cost: 3, tokens: 20000}
design_faults: {failed_writers: 3}
`

// designStatsScenario is grilling-stats plus three finished Designs with their
// -impl epics, so both stats sections have values.
func designStatsScenario() scenario {
	sc := spec.GrillingStats()
	// The base's slices and maps are shared with every scenario built on it.
	sc.Epics = slices.Clone(sc.Epics)
	sc.EpicMeta = maps.Clone(sc.EpicMeta)
	now := time.Now()
	stamp := func(daysAgo int) string { return now.AddDate(0, 0, -daysAgo).Format(time.RFC3339) }
	add := func(name string, daysAgo int, saved string, tickets ...ticket) {
		sc.Epics = append(sc.Epics, epic{Project: project, Name: name}, epic{Project: project, Name: name + "-impl", Tickets: tickets})
		sc.EpicMeta[project+":"+name] = fmt.Sprintf("status: done\nkind: map\ndesign_step: done\ncompleted_at: %s\n%s", stamp(daysAgo), saved)
		sc.EpicMeta[project+":"+name+"-impl"] = fmt.Sprintf("status: open\ncompleted_at: %[1]s\nmerged_at: %[1]s\n", stamp(daysAgo))
	}
	done := func(cost float64, actual int) servertest.TicketOpts {
		return servertest.TicketOpts{
			Status: "done", TotalTokens: 48_000, ActualCost: cost,
			ActualContextWindow: actual, PrefixTokens: 50_000, ExpectedContextWindow: 40_000,
		}
	}
	// Above twice its estimate, with a spec deviation.
	deviated := done(2, 150_000)
	deviated.Sections = "## Spec deviations\n\n- Narrowed the scope.\n"
	review := done(1, 90_000)
	review.Type = "code-review"
	fix := done(1, 90_000)
	fix.Parent = "03"
	verify := servertest.TicketOpts{Status: "done", Type: "verify"}
	add("stats-alpha", 1, statsAlphaSaved,
		ticket{ID: "01", Slug: "model", Opts: deviated},
		ticket{ID: "02", Slug: "api", Opts: done(4, 90_000)},
		ticket{ID: "03", Slug: "review", Opts: review},
		ticket{ID: "03a", Slug: "review-fix", Opts: fix},
		ticket{ID: "04", Slug: "verify", Opts: verify},
	)
	add("stats-beta", 2, statsBetaSaved,
		ticket{ID: "01", Slug: "schema", Opts: done(1, 90_000)},
		ticket{ID: "02", Slug: "loader", Opts: done(1, 90_000)},
		ticket{ID: "03", Slug: "page", Opts: done(1, 90_000)},
	)
	// No estimate, so no overrun share.
	add("stats-gamma", 3, statsGammaSaved,
		ticket{ID: "01", Slug: "copy", Opts: servertest.TicketOpts{Status: "done", TotalTokens: 48_000, ActualCost: 1}},
	)
	return sc
}
