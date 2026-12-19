package marketing

import (
	"time"

	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/spec/statspage"
	"github.com/elentok/gx/tickets/schema"
)

// historyShape is one project's archived Throughput history. Days are "days ago"
// from the seed time, so no day is quiet.
type historyShape struct {
	project string
	// mergedAgo is the day the archived epic merged.
	mergedAgo, added, removed int
	// mapCreatedAgo and mapDoneAgo differ, so Waiting for design moves.
	mapCreatedAgo, mapDoneAgo int
	// reviewAgo, verifyAgo and doneAgo are the days of the parents' work.
	reviewAgo, verifyAgo, doneAgo int
}

var histories = []historyShape{
	{web, 5, 820, 310, 7, 3, 6, 3, 1},
	{api, 3, 640, 480, 6, 1, 5, 2, 0},
	{mobile, 1, 410, 150, 5, 0, 4, 1, 2},
}

// historyTime stamps an archived epic's archived_at: the day builder's stamp.
func historyTime(b statspage.Builder, ago int) string { return "archived_at: " + b.At(ago) + "\n" }

// addHistory archives, in full, a merged epic with forks and a completed Design
// per project. Archived epics stay out of the sidebar and count in Throughput.
func addHistory(sc *spec.Scenario, now time.Time) {
	b := statspage.NewBuilder(now)
	for _, h := range histories {
		sc.Archived = append(sc.Archived,
			spec.ArchivedEpic{
				Project: h.project, Name: "history-impl", Full: true,
				Meta: b.Merged(h.mergedAgo, h.added, h.removed) + historyTime(b, 0),
				Body: "# History\n",
				Tickets: []spec.Ticket{
					b.Typed("01", schema.TypeCodeReview, h.reviewAgo), b.Fork("01a", "01", h.reviewAgo, h.reviewAgo),
					b.Typed("02", schema.TypeVerify, h.verifyAgo), b.Fork("02a", "02", h.verifyAgo, h.verifyAgo),
					b.Done("03", h.doneAgo), b.Fork("03a", "03", h.doneAgo, h.doneAgo),
				},
			},
			spec.ArchivedEpic{
				Project: h.project, Name: "history-design", Full: true,
				Meta: b.DesignMap(h.mapCreatedAgo) + "design_step: done\ncompleted_at: " + b.At(h.mapDoneAgo) + "\n" + historyTime(b, 0),
				Body: "# History design\n",
			},
		)
	}
}

// doneFollowUps are a project's finished follow-ups, created and finished on
// different days.
func doneFollowUps(b statspage.Builder, project string) []spec.Ticket {
	switch project {
	case web:
		return []spec.Ticket{b.FollowUp("01", 6, 4), b.FollowUp("02", 2, 0)}
	case api:
		return []spec.Ticket{b.FollowUp("01", 5, 3), b.FollowUp("02", 3, 1)}
	}
	return []spec.Ticket{b.FollowUp("01", 4, 2), b.FollowUp("02", 1, 0)}
}

// addFollowUps gives web and mobile a live follow-ups epic of done follow-ups.
// The api one comes from the judging variant, see Scenario.
func addFollowUps(sc *spec.Scenario, now time.Time) {
	b := statspage.NewBuilder(now)
	for _, p := range []string{web, mobile} {
		sc.Epics = append(sc.Epics, spec.Epic{Project: p, Name: "follow-ups", Tickets: doneFollowUps(b, p)})
	}
}
