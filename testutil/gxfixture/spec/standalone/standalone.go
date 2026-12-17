// Package standalone holds the scenario definitions that nothing else in spec
// shares code with, so spec keeps room under the size limits.
package standalone

import (
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

const project = limitseed.Project

type (
	ticket      = spec.Ticket
	epic        = spec.Epic
	scenario    = spec.Scenario
	sessionSpec = spec.SessionSpec
	// Git is the git hook type of spec.Scenario.GitSetup.
	Git = spec.Git
)

// newEpic and newTicket keep the literals keyed: vet rejects unkeyed fields of
// a struct from another package.
func newEpic(project, name string, tickets ...ticket) epic {
	return epic{Project: project, Name: name, Tickets: tickets}
}

func newTicket(id, slug string, opts servertest.TicketOpts) ticket {
	return ticket{ID: id, Slug: slug, Opts: opts}
}

// firstTicket is the one plain ticket most scenarios seed.
func firstTicket() ticket { return newTicket("01", "first", servertest.TicketOpts{}) }
