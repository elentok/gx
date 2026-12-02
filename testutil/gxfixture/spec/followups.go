package spec

import (
	"fmt"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/tickets"
)

// FollowUps is followUps for the scenarios in sub-packages.
var FollowUps = followUps

// followUps is a project's follow-ups epic with open bug and idea tickets.
func followUps(project string, bugs, ideas int) Epic {
	e := Epic{Project: project, Name: tickets.FollowUpsEpic}
	add := func(category string, n int) {
		for range n {
			id := fmt.Sprintf("%02d", len(e.Tickets)+1)
			address := fmt.Sprintf("%s:%s/%s", project, tickets.FollowUpsEpic, id)
			e.Tickets = append(e.Tickets, Ticket{id, fmt.Sprintf("%s-%s", category, id), servertest.TicketOpts{Category: category, OriginalAddress: address}})
		}
	}
	add("bug", bugs)
	add("idea", ideas)
	return e
}
