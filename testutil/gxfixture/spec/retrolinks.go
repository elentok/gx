package spec

import (
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

// RetroLinksQuietProject is the retro-links project with Retros switched off.
const RetroLinksQuietProject = "quiet"

// RetroLinkRepairStep is the migration retro-links leaves pending, so the server
// repairs the broken links at start.
const RetroLinkRepairStep = "retro-link-repair"

// RetroLinksTwoSliceScenario is the retro-links-two-slice scenario: a finished
// Design with two merged Slices, one with a done Retro and one with a draft Retro.
func RetroLinksTwoSliceScenario() Scenario {
	created := time.Now().Add(-time.Hour)
	stamped := "evolved_at: " + stamp(created) + "\n"
	merged := "status: open\ncompleted_at: " + stamp(created) + "\nmerged_at: " + stamp(created) + "\n" + stamped
	const design, first, second = "rl-two", "rl-two-impl", "rl-two-part-2"
	built := []Ticket{{"01", "built", servertest.TicketOpts{Status: "done", DoneAt: stamp(created)}}}

	var retros oneOffs
	retro := func(epicName string, opts servertest.TicketOpts) string {
		opts.Type, opts.Unique = "evolve", oneoff.RetroKey(project, epicName)
		return retros.add("evolve-"+epicName, opts)
	}
	firstRetro := retro(first, done("evolve", created, time.Minute, "Proposed one skill change."))
	retro(second, pending("draft", "evolve", created))

	return Scenario{
		Epics: []Epic{
			{project, design, nil},
			{project, first, built},
			{project, second, built},
			{project, tickets.OneOffsEpic, retros.tickets},
		},
		EpicMeta: map[string]string{
			project + ":" + design:              "status: open\nkind: map\n" + SlicesMeta(first, second) + stamped,
			project + ":" + first:               merged + "evolve_ticket: " + project + ":" + tickets.OneOffsEpic + "/" + firstRetro + "\n",
			project + ":" + second:              merged + "blocked_by: [" + first + "]\n",
			project + ":" + tickets.OneOffsEpic: "status: open\n",
		},
		DesignSteps: map[string]string{project + ":" + design: string(tickets.StepDone)},
		Hold:        true,
		Chat:        true,
	}
}

// RetroLinksScenario is the retro-links scenario: one epic per Retro case, and
// one per broken Retro link. Every ticket finishes just now, so the age-out
// sweep keeps them.
func RetroLinksScenario() Scenario {
	now := time.Now()
	created := now.Add(-time.Hour)
	stamped := "evolved_at: " + stamp(created) + "\n"
	finishedEpic := "status: open\ncompleted_at: " + stamp(created) + "\nmerged_at: " + stamp(created) + "\n"
	const design = "status: open\nkind: map\n"
	const skipped = "evolve_skipped: true\n"

	var retros, quiet, moved oneOffs
	// retro adds a Retro of project:epic to list and returns its id.
	retro := func(list *oneOffs, proj, epicName string, opts servertest.TicketOpts) string {
		opts.Type, opts.Unique = "evolve", oneoff.RetroKey(proj, epicName)
		return list.add("evolve-"+epicName, opts)
	}
	doneRetro := done("evolve", created, time.Minute, "Proposed one skill change.")
	// link is the epic stamp pointing at the ticket id of a one-offs epic.
	link := func(proj, epicName, id string) string {
		return stamped + "evolve_ticket: " + proj + ":" + epicName + "/" + id + "\n"
	}
	own := func(id string) string { return link(project, tickets.OneOffsEpic, id) }
	ownDone := func(epicName string) string { return own(retro(&retros, project, epicName, doneRetro)) }

	// The paused Retro comes first: every queued one waits for it. Hold keeps the
	// only unblocked open one running.
	needsYou := retro(&retros, project, "rl-needs-you", paused("self-reported", created))
	retro(&retros, project, "rl-running", pending("open", "evolve", created))
	queued := func(epicName string) {
		retro(&retros, project, epicName, pending("open", "evolve", created, needsYou))
	}
	queued("rl-queued")
	queued("rl-done-impl")
	queued("rl-cleanup-queued")
	retro(&retros, project, "rl-cleanup-draft", pending("draft", "evolve", created))

	meta := map[string]string{
		project + ":" + tickets.OneOffsEpic:                "status: open\n",
		project + ":" + tickets.ArchivedOneOffsEpic:        "status: draft\n",
		RetroLinksQuietProject + ":" + tickets.OneOffsEpic: "status: draft\n",
	}
	steps := map[string]string{}
	var epics []Epic
	built := []Ticket{{"01", "built", servertest.TicketOpts{Status: "done", DoneAt: stamp(created)}}}
	loop := func(name, frontmatter string) {
		epics = append(epics, Epic{project, name, built})
		meta[project+":"+name] = frontmatter
	}
	pair := func(proj, name, designMeta, implMeta string) {
		epics = append(epics, Epic{proj, name, nil}, Epic{proj, sliceslist.FirstEpic(name), built})
		steps[proj+":"+name] = string(tickets.StepDone)
		meta[proj+":"+name] = design + ImplSlicesMeta(name) + designMeta
		meta[proj+":"+sliceslist.FirstEpic(name)] = "status: open\n" + implMeta
	}

	// One Design per state of its own half; two pairs differ between the halves.
	pair(project, "rl-queued", stamped, "")
	pair(project, "rl-running", stamped, "")
	pair(project, "rl-needs-you", stamped, "")
	pair(project, "rl-done", ownDone("rl-done"), stamped)
	pair(project, "rl-skipped", stamped+skipped, ownDone("rl-skipped-impl"))
	pair(project, "rl-none", "", "")
	// The queued Retro of rl-done's impl half is "rl-done-impl" above.

	loop("rl-rerun", "status: open\n"+ownDone("rl-rerun"))
	queued("rl-rerun")
	loop("rl-dropped", "status: open\n"+ownDone("rl-dropped")+skipped)
	retro(&retros, project, "rl-dropped", finished("cancelled", "evolve", created, time.Minute, "Not needed."))

	quietID := retro(&quiet, RetroLinksQuietProject, "rl-quiet", doneRetro)
	pair(RetroLinksQuietProject, "rl-quiet", link(RetroLinksQuietProject, tickets.OneOffsEpic, quietID), "")

	loop("rl-cleanup-queued", finishedEpic+stamped)
	loop("rl-cleanup-draft", finishedEpic+stamped)

	// The live epic reuses the name of an archived one.
	loop("rl-reused", "status: open\n"+ownDone("rl-reused"))
	archivedMeta := "status: open\narchived_at: " + stamp(created) + "\n"
	archived := []ArchivedEpic{
		{Project: project, Name: "rl-reused", Meta: archivedMeta + ownDone("rl-reused"), Tickets: built},
		{Project: project, Name: "rl-archived", Meta: archivedMeta + "kind: map\ndesign_step: done\n" + ImplSlicesMeta("rl-archived") + ownDone("rl-archived")},
		{Project: project, Name: "rl-archived-impl", Meta: archivedMeta + ownDone("rl-archived-impl"), Tickets: built},
	}

	// Broken links: each target is wrong in one way only.
	otherKey := retro(&retros, project, "rl-somebody-else", doneRetro)
	loop("rl-broken-key", "status: open\n"+own(otherKey))
	underArchive := doneRetro
	underArchive.Unique = oneoff.RetroKey(project, "rl-broken-archive")
	archived = append(archived, ArchivedEpic{
		Project: project, Name: tickets.OneOffsEpic, Meta: "status: draft\n",
		Tickets: []Ticket{{"90", "evolve-rl-broken-archive", underArchive}},
	})
	loop("rl-broken-archive", "status: open\n"+own("90"))
	loop("rl-broken-missing", "status: open\n"+own("99"))
	movedRetro := func(epicName, oldID string) {
		opts := doneRetro
		opts.OriginalAddress = project + ":" + tickets.OneOffsEpic + "/" + oldID
		retro(&moved, project, epicName, opts)
	}
	movedRetro("rl-broken-ambiguous", "80")
	movedRetro("rl-broken-ambiguous", "80")
	loop("rl-broken-ambiguous", "status: open\n"+own("80"))
	movedRetro("rl-old-address", "81")
	loop("rl-old-address", "status: open\n"+own("81"))

	epics = append(epics,
		Epic{project, tickets.OneOffsEpic, retros.tickets},
		Epic{project, tickets.ArchivedOneOffsEpic, moved.tickets},
		Epic{RetroLinksQuietProject, tickets.OneOffsEpic, quiet.tickets},
	)
	return Scenario{
		Epics:             epics,
		Archived:          archived,
		EpicMeta:          meta,
		DesignSteps:       steps,
		ProjectExtra:      map[string]string{RetroLinksQuietProject: `,"evolve":false`},
		PendingMigrations: []string{RetroLinkRepairStep},
		Queue:             []string{project + ":" + tickets.OneOffsEpic},
		Hold:              true,
		Chat:              true,
	}
}
