package slices

import (
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	// DraftsDir is the folder of a Design's directory that holds its draft files.
	DraftsDir = "drafts"
	// DraftManifestName is the publish manifest inside DraftsDir.
	DraftManifestName = "manifest.yaml"
)

// ManifestPath is the publish manifest of the Design at designDir.
func ManifestPath(designDir string) string {
	return filepath.Join(designDir, DraftsDir, DraftManifestName)
}

// Of is the Slices of a Design, in order: its list, else the Slices its draft
// manifest plans, else the single first Slice.
func Of(design, designDir, designBranch string, list []Entry) []Entry {
	if len(list) > 0 {
		return Clone(list)
	}
	names := plannedEpics(designDir)
	if len(names) == 0 {
		names = []string{FirstEpic(design)}
	}
	out := make([]Entry, len(names))
	for i, name := range names {
		out[i] = Entry{Epic: name, Branch: BranchFor(design, designBranch, name)}
	}
	return out
}

// plannedEpics is the Slice epic names the draft manifest plans, in plan order.
// It ignores the rest of the manifest. A missing or unreadable manifest, and the
// bare-list form, plan none.
func plannedEpics(designDir string) []string {
	if designDir == "" {
		return nil
	}
	data, err := os.ReadFile(ManifestPath(designDir))
	if err != nil {
		return nil
	}
	var doc struct {
		Slices []Entry `yaml:"slices"`
	}
	if yaml.Unmarshal(data, &doc) != nil {
		return nil
	}
	var names []string
	for _, e := range doc.Slices {
		if e.Epic != "" {
			names = append(names, e.Epic)
		}
	}
	return names
}

// designNamed is the Design name a Slice epic name is built from, numbered or
// not. It checks the name only.
func designNamed(epic string) (string, bool) {
	if design, ok := FirstOf(epic); ok {
		return design, true
	}
	i := strings.LastIndex(epic, implSuffix+"-")
	if i <= 0 || Number(epic[:i], epic) <= 0 {
		return "", false
	}
	return epic[:i], true
}
