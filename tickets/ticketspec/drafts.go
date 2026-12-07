package ticketspec

import (
	"path/filepath"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/slicelookup"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

const (
	// DraftsDir is the folder of a Design's map that holds its draft files.
	DraftsDir = sliceslist.DraftsDir
	// DraftManifestName is the publish manifest inside DraftsDir.
	DraftManifestName = sliceslist.DraftManifestName
	// DraftPlanName is the copy of a Design's draft plan inside DraftsDir.
	DraftPlanName = "draft-plan.yaml"
)

// DraftManifestPath is the publish manifest of the map at mapDir.
func DraftManifestPath(mapDir string) string {
	return sliceslist.ManifestPath(mapDir)
}

// DesignDrafts reports the Design of epic: epic itself when it is a map, the
// Design it is a Slice of, or the Design whose command address it is. base is
// that name, and manifest is the manifest in the map's drafts folder, or empty
// when epic belongs to no Design.
func DesignDrafts(projectDir, epic string) (base, manifest string) {
	base = epic
	if design, ok, _ := slicelookup.DesignOf(projectDir, epic); ok { // an unreadable project reads as no Design
		base = design
	} else if design, ok := sliceslist.FirstOf(epic); ok && tickets.LoadEpic(projectDir, design).IsMap {
		// <design>-impl is what the draft and publish commands take, whatever
		// the Slices are named.
		base = design
	}
	if !tickets.LoadEpic(projectDir, base).IsMap {
		return base, ""
	}
	return base, DraftManifestPath(filepath.Join(projectDir, base))
}
