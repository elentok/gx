// Package slicepages builds the slice-pages fixture scenario. It is a
// sub-package of spec because spec is at its sizeguard limit.
package slicepages

import (
	"fmt"
	"slices"
	"strings"
	"time"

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

// Slice describes one Slice epic of a Design: its title, the Slice it needs
// and its tickets.
type Slice struct {
	Epic, Title, Needs string
	Tickets            []spec.Ticket
}

const stampLayout = "2006-01-02T15:04:05Z"

var doneTime = time.Date(2026, 2, 10, 10, 0, 0, 0, time.UTC)

// numbered is total tickets, the first done of them done at the given time.
func numbered(done, total int, at time.Time) []spec.Ticket {
	out := make([]spec.Ticket, total)
	for i := range out {
		id := fmt.Sprintf("%02d", i+1)
		out[i] = spec.Ticket{ID: id, Slug: "step-" + id}
		if i < done {
			out[i].Opts = servertest.TicketOpts{Status: "done", DoneAt: at.UTC().Format(stampLayout)}
		}
	}
	return out
}

// Slices is the Design epic Design at its Branch step with the given Slices
// chained by blocked_by. The first Slice is merged: completed at done, merged
// an hour later.
func Slices(all []Slice, done time.Time) spec.Scenario {
	var sc spec.Scenario
	AddSlices(&sc, project, Design, "status: open\nkind: map\n", all)
	if len(all) > 0 {
		sc.EpicMeta[project+":"+all[0].Epic] += "completed_at: " + done.UTC().Format(stampLayout) + "\nmerged_at: " + done.Add(time.Hour).UTC().Format(stampLayout) + "\n"
	}
	return sc
}

// AddSlices appends an unqueued Design at Branch and its Slice epics to sc.
// meta is the Design's frontmatter, without the slices list.
func AddSlices(sc *spec.Scenario, project, design, meta string, all []Slice) {
	if sc.EpicMeta == nil {
		sc.EpicMeta = map[string]string{}
	}
	if sc.DesignSteps == nil {
		sc.DesignSteps = map[string]string{}
	}
	addr := project + ":" + design
	sc.Epics = append(sc.Epics, spec.Epic{Project: project, Name: design})
	sc.DesignSteps[addr] = string(tickets.StepBranch)
	var entries strings.Builder
	for i, s := range all {
		fmt.Fprintf(&entries, "  - epic: %[1]s\n    branch: %[1]s\n    title: %[2]s\n", s.Epic, s.Title)
		if s.Needs != "" {
			fmt.Fprintf(&entries, "    needs: [%s]\n", s.Needs)
		}
		sliceMeta := "status: open\n"
		if i > 0 {
			sliceMeta += "blocked_by: [" + all[i-1].Epic + "]\n"
		}
		sc.EpicMeta[project+":"+s.Epic] = sliceMeta
		sc.Epics = append(sc.Epics, spec.Epic{Project: project, Name: s.Epic, Tickets: s.Tickets})
	}
	sc.EpicMeta[addr] = meta + "slices:\n" + entries.String()
}

// list is the Design at its Branch step with six Slices: the first merged, the
// second running, the third queued behind it and the rest not queued.
func list() spec.Scenario {
	second := numbered(3, 7, doneTime)
	second[3].Opts.Title = "Rename an item"
	second[4].Opts.Title = "Delete an item"
	second[5].Opts.BlockedBy = []string{"04"}
	third := numbered(0, 6, doneTime)
	third[1].Opts.BlockedBy = []string{"01"}
	sixth := numbered(0, 5, doneTime)
	sixth[1].Opts.Base = Slice5 + "/01"
	sc := Slices([]Slice{
		{Slice1, "Read the list", "", numbered(8, 8, doneTime)},
		{Slice2, "Change the list", Slice1, second},
		{Slice3, "Share the list", Slice1, third},
		{Slice4, "Export the list", Slice2, numbered(0, 4, doneTime)},
		{Slice5, "Print the list", Slice4, numbered(0, 3, doneTime)},
		{Slice6, "Archive old lists", Slice2, sixth},
	}, doneTime)
	plain := spec.Epic{Project: project, Name: Plain, Tickets: numbered(1, 2, doneTime)}
	sc.Epics = slices.Insert(sc.Epics, 1, plain)
	sc.Queue = []string{project + ":" + Slice2, project + ":" + Slice3, project + ":" + Plain}
	sc.Hold = true
	return sc
}
