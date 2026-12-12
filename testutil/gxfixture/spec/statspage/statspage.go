// Package statspage builds the stats-page scenario.
package statspage

import (
	"fmt"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/perfdata"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets/schema"
)

const (
	project = limitseed.Project
	docs    = "docs-site"
)

type (
	epic   = spec.Epic
	ticket = spec.Ticket
)

// builder dates the data relative to the day the fixture starts. Days are named
// by "days ago"; 4 days ago stays quiet, and nothing the tests rely on is 8 to
// 13 days ago.
type builder struct{ now time.Time }

// at is noon of that day, or its midnight when noon is still ahead.
func (b builder) at(ago int) string {
	midnight := limitseed.LocalMidnight(b.now).AddDate(0, 0, -ago)
	if noon := midnight.Add(12 * time.Hour); !noon.After(b.now) {
		return noon.Format(time.RFC3339)
	}
	return midnight.Format(time.RFC3339)
}

func (b builder) done(id string, ago int) ticket {
	return ticket{ID: id, Slug: "work-" + id, Opts: servertest.TicketOpts{Status: "done", DoneAt: b.at(ago)}}
}

func (b builder) typed(id string, typ schema.TicketType, ago int) ticket {
	t := b.done(id, ago)
	t.Opts.Type = string(typ)
	return t
}

// fork is a done child of parent, created on createdAgo.
func (b builder) fork(id, parent string, createdAgo, doneAgo int) ticket {
	t := b.done(id, doneAgo)
	t.Opts.Parent, t.Opts.CreatedAt = parent, b.at(createdAgo)
	return t
}

func (b builder) followUp(id string, createdAgo, doneAgo int) ticket {
	t := b.done(id, doneAgo)
	t.Opts.Category, t.Opts.CreatedAt = "bug", b.at(createdAgo)
	return t
}

// history is an open epic with a ticket every third day from first to 89 days ago.
func (b builder) history(project string, first int) epic {
	e := epic{Project: project, Name: "history"}
	for ago := first; ago <= 89; ago += 3 {
		e.Tickets = append(e.Tickets, b.done(fmt.Sprintf("%02d", len(e.Tickets)+1), ago))
	}
	return e
}

// merged is the frontmatter of an epic merged on that day.
func (b builder) merged(ago, added, removed int) string {
	return fmt.Sprintf("status: open\ncompleted_at: %s\nmerged_at: %s\nlines_added: %d\nlines_removed: %d\n",
		b.at(ago), b.at(ago), added, removed)
}

// designMap is the frontmatter of a map still being designed.
func (b builder) designMap(createdAgo int) string {
	return "status: open\nkind: map\ncreated_at: " + b.at(createdAgo) + "\n"
}

// Scenario is a server whose Stats page has data on every card.
func Scenario(now time.Time) spec.Scenario {
	b := builder{now}
	epics := []epic{
		{Project: project, Name: "checkout", Tickets: []ticket{
			b.done("01", 7), b.fork("01a", "01", 6, 6),
			b.typed("02", schema.TypeCodeReview, 6), b.fork("02a", "02", 6, 5),
			b.done("03", 5),
		}},
		{Project: docs, Name: "search", Tickets: []ticket{
			b.typed("01", schema.TypeVerify, 3), b.fork("01a", "01", 3, 3),
			b.done("02", 2),
		}},
		{Project: project, Name: "payments", Tickets: []ticket{
			b.done("01", 1),
			b.typed("02", schema.TypeCodeReview, 1), b.fork("02a", "02", 1, 0),
			{ID: "03", Slug: "refunds"},
		}},
		{Project: docs, Name: "themes", Tickets: []ticket{
			b.typed("01", schema.TypeVerify, 0), b.fork("01a", "01", 0, 0),
			b.done("02", 3), b.fork("02a", "02", 2, 2),
		}},
		{Project: project, Name: "follow-ups", Tickets: []ticket{b.followUp("01", 7, 5), b.followUp("02", 3, 2)}},
		{Project: docs, Name: "follow-ups", Tickets: []ticket{b.followUp("01", 6, 3), b.followUp("02", 1, 0)}},
		// Three maps, so the number waiting for design changes over the days.
		{Project: project, Name: "billing-redesign"},
		{Project: docs, Name: "nav-map"},
		{Project: project, Name: "reports-map"},
		b.history(project, 14),
		b.history(docs, 16),
	}
	addLaunches(epics)
	addClaudeSessions(epics, limitseed.ClaudeSeed(now))
	return spec.Scenario{
		Epics:         epics,
		Conversations: func(time.Time) (time.Time, []conversations.Record) { return b.conversationRecords() },
		StoreSeed:     b.storeSeed(epics),
		WebPerf:       perfdata.WebPerfFull,
		EpicMeta: map[string]string{
			project + ":checkout": b.merged(5, 800, 700),
			docs + ":search":      b.merged(2, 650, 450),
			project + ":billing-redesign": b.designMap(7) +
				"design_step: done\ncompleted_at: " + b.at(2) + "\n",
			docs + ":nav-map":        b.designMap(6),
			project + ":reports-map": b.designMap(3),
		},
		LimitBurn:  true,
		LimitShape: "stats-page",
		ClaudePoll: true,
		// The seeded transcripts go through the real import and fill at start.
		PendingMigrations: []string{"spend-store-import"},
		Restart:           &spec.RestartSpec{StartsUp: true},
	}
}
