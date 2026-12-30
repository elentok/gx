package spec

import (
	"maps"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/mapfiles"
	"github.com/elentok/gx/tickets"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

// The map-page epics, all in the demo project. Each Design but MapPageNoImpl has
// an -impl epic; MapPageNoMap is an -impl epic whose map does not exist.
const (
	MapPageLive     = "map-live"
	MapPageArchived = "map-old"
	MapPageNoImpl   = "map-solo"
	MapPageNoMap    = "no-map-impl"

	// MapPageImages is how many images each of the live and the archived map holds.
	MapPageImages = 2
)

// MapPageScenario is the map-page scenario: maps with every section and both
// ticket link forms, live and archived. Tickets finish just now, so the age-out
// sweep keeps them.
func MapPageScenario(now time.Time) Scenario {
	built := []Ticket{{"01", "built", servertest.TicketOpts{Status: "done", DoneAt: stamp(now)}}}
	questions := []Ticket{
		{"01", "pick-layout", servertest.TicketOpts{Type: "grilling", Status: "done", DoneAt: stamp(now)}},
		{"02", "keep-history", servertest.TicketOpts{Type: "grilling", Status: "done", DoneAt: stamp(now)}},
	}
	const design = "status: open\nkind: map\n"
	archivedMeta := "status: open\narchived_at: " + stamp(now) + "\n"
	live, solo := project+":"+MapPageLive, project+":"+MapPageNoImpl
	liveBlock, files := mapfiles.Seed(RootToken, project+"/"+MapPageLive)
	oldBlock, oldFiles := mapfiles.Seed(RootToken, project+"/.archive/"+MapPageArchived)
	maps.Copy(files, oldFiles)

	return Scenario{
		Files: files,
		Epics: []Epic{
			{project, MapPageLive, questions},
			{project, sliceslist.FirstEpic(MapPageLive), built},
			{project, MapPageNoImpl, questions},
			{project, MapPageNoMap, built},
		},
		DesignSteps: map[string]string{live: string(tickets.StepDone), solo: string(tickets.StepChart)},
		EpicMeta:    map[string]string{live: design + ImplSlicesMeta(MapPageLive), solo: design},
		EpicBody: map[string]string{
			live: mapPageBody(MapPageLive, MapPageLive, MapPageImages, liveBlock),
			solo: mapPageBody(MapPageNoImpl, MapPageNoImpl, 0, ""),
		},
		EpicImages: map[string]int{live: MapPageImages},
		Archived: []ArchivedEpic{
			{
				Project: project, Name: MapPageArchived, Tickets: questions,
				Meta:   archivedMeta + "kind: map\ndesign_step: done\n" + ImplSlicesMeta(MapPageArchived),
				Body:   mapPageBody(MapPageArchived, ".archive/"+MapPageArchived, MapPageImages, oldBlock),
				Images: MapPageImages,
			},
			{Project: project, Name: sliceslist.FirstEpic(MapPageArchived), Meta: archivedMeta, Tickets: built},
		},
	}
}

// mapPageBody is the body of the map named name, kept in the project's folder
// dir, listing images saved images and then the "Files:" block files. "Parked"
// is its empty section.
func mapPageBody(name, dir string, images int, files string) string {
	var list string
	if images > 0 {
		list = "\n" + SeededImagesList(dir, images) + "\n\n" + files + "\n"
	}
	return `## Initial prompt

Show a map on its own page, so a person can read a Design without opening files.
` + list + `
## Destination

A **Map page** that shows every section of a map and its images.

## Notes

- Read the [mock guide](https://example.com/mock-guide) first.
- The page updates live.

## Decisions so far

- [Pick the layout](` + project + `:` + name + `/01): one column, sections in file order.
- [Keep the history](issues/02-keep-history.md): archived maps stay readable.

## Not yet specified

- How a very long section folds.

## Parked

## Out of scope

- Editing a map in the browser.

## Forked out

- Search across maps became its own idea.
`
}
