package ticketspec

import (
	"path/filepath"
	"strings"

	"github.com/elentok/gx/tickets"
)

const (
	// DraftsDir is the folder of a Design's map that holds its draft files.
	DraftsDir = "drafts"
	// DraftManifestName is the publish manifest inside DraftsDir.
	DraftManifestName = "manifest.yaml"
)

// DraftManifestPath is the publish manifest of the map at mapDir.
func DraftManifestPath(mapDir string) string {
	return filepath.Join(mapDir, DraftsDir, DraftManifestName)
}

// DesignDrafts reports the Design of epic: the map named epic without the -impl
// suffix. base is that name, and manifest is the manifest in the map's drafts
// folder, or empty when epic belongs to no Design.
func DesignDrafts(projectDir, epic string) (base, manifest string) {
	base = strings.TrimSuffix(epic, tickets.ImplEpicSuffix)
	if !tickets.LoadEpic(projectDir, base).IsMap {
		return base, ""
	}
	return base, DraftManifestPath(filepath.Join(projectDir, base))
}
