package catalog

import (
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/questionseed"
)

func init() {
	Scenarios["epic-order"] = epicOrderScenario()
}

// orderDay is the one past day of every stamp in the epic-order scenario.
const orderDay = "2026-01-12T"

func orderStamp(clock string) string { return orderDay + clock + ":00Z" }

// orderDone is a done ticket that ran from claimed to done (both "15:04").
func orderDone(claimed, done string) servertest.TicketOpts {
	opts := servertest.TicketOpts{Status: "done", ClaimedAt: orderStamp(claimed), DoneAt: orderStamp(done), TotalTokens: 48_000, ActualCost: 0.42}
	from, errFrom := time.Parse(time.RFC3339, opts.ClaimedAt)
	to, errTo := time.Parse(time.RFC3339, opts.DoneAt)
	if errFrom != nil || errTo != nil {
		panic("epic-order: bad stamp " + claimed + " or " + done)
	}
	opts.ElapsedTime = int(to.Sub(from).Seconds())
	return opts
}

func orderFork(parent string, opts servertest.TicketOpts) servertest.TicketOpts {
	opts.Parent = parent
	return opts
}

func orderClaimed(clock string) servertest.TicketOpts {
	return servertest.TicketOpts{Status: "claimed", ClaimedAt: orderStamp(clock)}
}

func orderCancelled(clock string) servertest.TicketOpts {
	return servertest.TicketOpts{Status: "cancelled", CancelledAt: orderStamp(clock)}
}

func orderOpen(blockedBy ...string) servertest.TicketOpts {
	return servertest.TicketOpts{BlockedBy: blockedBy}
}

// epicOrderScenario shows every run order case: an epic in the middle of its
// run and a finished one. Nothing is queued, so the seeded statuses hold still.
func epicOrderScenario() scenario {
	const mid, finished = "order-mid-run-epic", "order-finished-epic"
	review := orderDone("10:30", "10:40")
	review.Type = "code-review"
	verify := orderOpen()
	verify.Type = "verify"
	return scenario{
		Epics: []epic{
			{Project: project, Name: mid, Tickets: []ticket{
				{ID: "01", Slug: "schema", Opts: orderDone("09:00", "09:10")},
				{ID: "01a", Slug: "schema-defaults", Opts: orderFork("01", orderDone("09:12", "09:18"))},
				{ID: "02", Slug: "read-the-run-order-from-the-ticket-stamps-and-forks", Opts: orderDone("09:20", "09:28")},
				{ID: "03", Slug: "wire-types", Opts: orderDone("09:40", "09:47")},
				{ID: "03a", Slug: "wire-types-cleanup", Opts: orderFork("03", orderDone("09:48", "09:55"))},
				{ID: "04", Slug: "loader", Opts: orderDone("09:30", "09:38")},
				{ID: "05", Slug: "drop-the-old-sort", Opts: orderCancelled("09:57")},
				{ID: "06", Slug: "cache", Opts: orderDone("10:00", "10:12")},
				{ID: "07", Slug: "pick-the-phone-layout", Opts: servertest.TicketOpts{PauseReason: "self-reported", ClaimedAt: orderStamp("10:15")}},
				{ID: "08", Slug: "review-the-run-order", Opts: review},
				{ID: "08a", Slug: "fix-tie-between-two-tickets-claimed-in-the-same-second", Opts: orderFork("08", orderDone("10:45", "10:52"))},
				{ID: "08b", Slug: "fix-names", Opts: orderFork("08", orderDone("10:55", "11:02"))},
				{ID: "08c", Slug: "fix-empty-epic", Opts: orderFork("08", orderDone("11:05", "11:14"))},
				{ID: "08d", Slug: "fix-docs", Opts: orderFork("08", orderDone("11:16", "11:21"))},
				{ID: "08e", Slug: "fix-flaky-sort-test", Opts: orderFork("08", orderDone("11:24", "11:36"))},
				{ID: "08f", Slug: "fix-cancelled-rows", Opts: orderFork("08", orderClaimed("11:40"))},
				{ID: "09", Slug: "epic-page-rows", Opts: orderClaimed("11:45")},
				{ID: "09a", Slug: "epic-page-rows-on-a-narrow-phone-screen", Opts: orderFork("09", orderOpen())},
				{ID: "10", Slug: "folds", Opts: orderOpen("11")},
				{ID: "11", Slug: "fold-state", Opts: orderOpen()},
				{ID: "12", Slug: "keep-the-open-folds-after-a-reload-of-the-epic-page", Opts: orderOpen("09")},
				{ID: "13", Slug: "verify-the-epic-page", Opts: verify},
				{ID: "14", Slug: "help-text", Opts: orderOpen()},
				{ID: "15", Slug: "sort-menu", Opts: servertest.TicketOpts{Status: "draft"}},
				{ID: "16", Slug: "remember-the-picked-sort", Opts: orderOpen("15")},
			}},
			{Project: project, Name: finished, Tickets: []ticket{
				{ID: "01", Slug: "model", Opts: orderDone("13:00", "13:08")},
				{ID: "02", Slug: "store-the-claim-and-done-stamps-of-every-ticket", Opts: orderDone("13:10", "13:21")},
				{ID: "03", Slug: "api", Opts: orderDone("13:25", "13:34")},
				{ID: "03a", Slug: "api-errors", Opts: orderFork("03", orderDone("13:36", "13:42"))},
				{ID: "03b", Slug: "api-page-size", Opts: orderFork("03", orderDone("13:45", "13:50"))},
				{ID: "04", Slug: "list-view", Opts: orderDone("13:55", "14:07")},
				{ID: "05", Slug: "detail-view", Opts: orderDone("14:10", "14:19")},
				{ID: "06", Slug: "export-to-a-spreadsheet", Opts: orderCancelled("14:22")},
				{ID: "07", Slug: "release-notes", Opts: orderDone("14:25", "14:31")},
			}},
		},
		EpicMeta: map[string]string{
			project + ":" + finished: "status: open\ncompleted_at: " + orderStamp("14:40") + "\nmerged_at: " + orderStamp("14:50") + "\n",
		},
		Questions: map[string]questionseed.Question{
			project + ":" + mid + "/07": {
				Summary: "Should the phone show one column of tickets or two?",
				Handoff: "Seeded handoff: the phone layout waits on this answer.",
			},
		},
	}
}
