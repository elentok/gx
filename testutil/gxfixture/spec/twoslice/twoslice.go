// Package twoslice defines the scenario of one Design with two Slices. It is a
// sub-package of spec because spec is at its sizeguard limit.
package twoslice

import (
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
)

const project = limitseed.Project

// Names of the two-slice scenario: the Design and its Slices, in list order.
const (
	Design = "two"
	Slice1 = "two-impl"
	Slice2 = "two-part-2"
)

// Scenario is the Design `two` at its Branch step with two Slices: Slice1 holds
// three tickets, two of them done, and Slice2 waits on it with two open ones.
func Scenario() spec.Scenario {
	done := servertest.TicketOpts{Status: "done"}
	open := servertest.TicketOpts{}
	design := project + ":" + Design
	return spec.Scenario{
		Epics: []spec.Epic{
			{Project: project, Name: Design},
			{Project: project, Name: Slice1, Tickets: []spec.Ticket{
				{ID: "01", Slug: "first", Opts: done},
				{ID: "02", Slug: "second", Opts: done},
				{ID: "03", Slug: "third", Opts: open},
			}},
			{Project: project, Name: Slice2, Tickets: []spec.Ticket{
				{ID: "01", Slug: "fourth", Opts: open},
				{ID: "02", Slug: "fifth", Opts: open},
			}},
		},
		DesignSteps: map[string]string{design: string(tickets.StepBranch)},
		EpicMeta: map[string]string{
			design:                 "status: open\nkind: map\n" + spec.SlicesMeta(Slice1, Slice2),
			project + ":" + Slice1: "status: open\n",
			project + ":" + Slice2: "status: open\nblocked_by: [" + Slice1 + "]\n",
		},
	}
}
