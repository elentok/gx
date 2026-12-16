// Package slicepages builds the slice-pages fixture scenario. It is a
// sub-package of spec because spec is at its sizeguard limit.
package slicepages

import (
	"fmt"
	"strings"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	initiativespec "github.com/elentok/gx/testutil/gxfixture/spec/initiative"
	"github.com/elentok/gx/tickets"
)

const project = limitseed.Project

// Shapes are the --shape names of the slice-pages scenario; the first is the default.
var Shapes = []string{"list", "initiative", "removed-done", "stopping"}

// Names of the scenario: the split Design, its Slices in list order, and an
// epic that is no Slice.
const (
	Design = "big"
	Slice1 = "big-impl"
	Slice2 = "big-impl-2"
	Slice3 = "big-impl-3"
	Slice4 = "big-impl-4"
	Slice5 = "big-impl-5"
	Slice6 = "big-impl-6"
	Plain  = "fix-login"
)

const doneAt = "2026-02-10T10:00:00Z"

// Scenario is the slice-pages scenario in the given shape.
func Scenario(shape string) (spec.Scenario, bool) {
	switch shape {
	case "list":
		return list(), true
	case "removed-done":
		return removedDone(), true
	case "stopping":
		return stopping(), true
	case "initiative":
		return initiativespec.InitiativeSliceListScenario(Design, Slice1, Slice2, Slice3, Slice4, Slice5, Slice6), true
	}
	return spec.Scenario{}, false
}

type slice struct {
	epic, title, needs string
	tickets            []spec.Ticket
}

// numbered is total tickets, the first done of them done.
func numbered(done, total int) []spec.Ticket {
	out := make([]spec.Ticket, total)
	for i := range out {
		id := fmt.Sprintf("%02d", i+1)
		out[i] = spec.Ticket{ID: id, Slug: "step-" + id}
		if i < done {
			out[i].Opts = servertest.TicketOpts{Status: "done", DoneAt: doneAt}
		}
	}
	return out
}

// list is the Design at its Branch step with six Slices: the first merged, the
// second running, the third queued behind it and the rest not queued.
func list() spec.Scenario {
	second := numbered(3, 7)
	second[3].Opts.Title = "Rename an item"
	second[4].Opts.Title = "Delete an item"
	second[5].Opts.BlockedBy = []string{"04"}
	third := numbered(0, 6)
	third[1].Opts.BlockedBy = []string{"01"}
	sixth := numbered(0, 5)
	sixth[1].Opts.Base = Slice5 + "/01"
	all := []slice{
		{Slice1, "Read the list", "", numbered(8, 8)},
		{Slice2, "Change the list", Slice1, second},
		{Slice3, "Share the list", Slice1, third},
		{Slice4, "Export the list", Slice2, numbered(0, 4)},
		{Slice5, "Print the list", Slice4, numbered(0, 3)},
		{Slice6, "Archive old lists", Slice2, sixth},
	}

	design := project + ":" + Design
	sc := spec.Scenario{
		Epics: []spec.Epic{
			{Project: project, Name: Design},
			{Project: project, Name: Plain, Tickets: numbered(1, 2)},
		},
		DesignSteps: map[string]string{design: string(tickets.StepBranch)},
		EpicMeta:    map[string]string{},
		Queue:       []string{project + ":" + Slice2, project + ":" + Slice3, project + ":" + Plain},
		Hold:        true,
	}
	var entries strings.Builder
	for i, s := range all {
		fmt.Fprintf(&entries, "  - epic: %[1]s\n    branch: %[1]s\n    title: %[2]s\n", s.epic, s.title)
		if s.needs != "" {
			fmt.Fprintf(&entries, "    needs: [%s]\n", s.needs)
		}
		meta := "status: open\n"
		if s.epic == Slice1 {
			meta += "completed_at: " + doneAt + "\nmerged_at: 2026-02-10T11:00:00Z\n"
		}
		if i > 0 {
			meta += "blocked_by: [" + all[i-1].epic + "]\n"
		}
		sc.EpicMeta[project+":"+s.epic] = meta
		sc.Epics = append(sc.Epics, spec.Epic{Project: project, Name: s.epic, Tickets: s.tickets})
	}
	sc.EpicMeta[design] = "status: open\nkind: map\nslices:\n" + entries.String()
	return sc
}
