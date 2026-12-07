package ticketspec

import (
	"path/filepath"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/slicelookup"
)

const (
	// DraftsDir is the folder of a Design's map that holds its draft files.
	DraftsDir = "drafts"
	// DraftManifestName is the publish manifest inside DraftsDir.
	DraftManifestName = "manifest.yaml"
	// DraftPlanName is the copy of a Design's draft plan inside DraftsDir.
	DraftPlanName = "draft-plan.yaml"
)

// DraftManifestPath is the publish manifest of the map at mapDir.
func DraftManifestPath(mapDir string) string {
	return filepath.Join(mapDir, DraftsDir, DraftManifestName)
}

// DesignDrafts reports the Design of epic: epic itself when it is a map, or the
// Design it is a Slice of. base is that name, and manifest is the manifest in
// the map's drafts folder, or empty when epic belongs to no Design.
func DesignDrafts(projectDir, epic string) (base, manifest string) {
	base = epic
	if design, ok, _ := slicelookup.DesignOf(projectDir, epic); ok { // an unreadable project reads as no Design
		base = design
	}
	if !tickets.LoadEpic(projectDir, base).IsMap {
		return base, ""
	}
	return base, DraftManifestPath(filepath.Join(projectDir, base))
}
