package ticketspec

import (
	"errors"
	"fmt"
	"strings"

	"github.com/elentok/gx/tickets/schema"
)

const (
	// CodeAreasHeading is the map section the spec writer saves, one `### <name>`
	// block per code area.
	CodeAreasHeading = "Code areas"
	// areaPointersHeading is the generated body section holding a ticket's block.
	// It is not part of "Where to look": the file overlap check reads that, and
	// the tickets of one area would all collide.
	areaPointersHeading = "Area pointers"
	// NoArea is the plan's `area` for a ticket outside every area.
	NoArea = "none"
)

// ApplyCodeAreas checks the plan's `area` keys against mapBody and fills each
// ticket's AreaPointers. A map with no section takes no area; with one, every
// agent-written ticket names an area or NoArea.
func ApplyCodeAreas(plan *DraftPlan, mapBody string) error {
	hasSection := schema.HasSection(mapBody, CodeAreasHeading)
	names, blocks := codeAreas(schema.Section(mapBody, CodeAreasHeading))
	known := strings.Join(names, ", ")
	if known == "" {
		known = "none"
	}
	var errs []error
	fail := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	for i := range plan.Tickets {
		t := &plan.Tickets[i]
		switch block, ok := blocks[t.Area]; {
		case t.Area == "" && hasSection && t.Type != string(schema.TypeVerify):
			fail("%s: name its `area` (or `%s`); the map's areas: %s", t.Slug, NoArea, known)
		case t.Area == "" || t.Area == NoArea:
		case !hasSection:
			fail("%s: remove `area`: the map has no %q section", t.Slug, CodeAreasHeading)
		case !ok:
			fail("%s: unknown area %q; the map's areas: %s", t.Slug, t.Area, known)
		default:
			t.AreaPointers = block
		}
	}
	return errors.Join(errs...)
}

// codeAreas splits the section into its blocks, heading line included.
func codeAreas(section string) (names []string, blocks map[string]string) {
	blocks = map[string]string{}
	for _, chunk := range strings.Split("\n"+section, "\n### ")[1:] {
		name, _, _ := strings.Cut(chunk, "\n")
		name = strings.TrimSpace(name)
		names = append(names, name)
		blocks[name] = "### " + strings.TrimSpace(chunk)
	}
	return names, blocks
}
