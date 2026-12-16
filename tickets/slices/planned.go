package slices

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	stdslices "slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/elentok/gx/tickets/statcache"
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
//
// planned is the Slice records of the draft manifest, from ReadPlanned. Of does
// no IO.
func Of(design, designBranch string, list, planned []Entry) []Entry {
	if len(list) > 0 {
		return Clone(list)
	}
	var names []string
	for _, e := range planned {
		if e.Epic != "" {
			names = append(names, e.Epic)
		}
	}
	if len(names) == 0 {
		names = []string{FirstEpic(design)}
	}
	out := make([]Entry, len(names))
	for i, name := range names {
		out[i] = Entry{Epic: name, Branch: BranchFor(design, designBranch, name)}
	}
	return out
}

// ManifestRecordsNeeds reports that the draft manifest of the Design at
// designDir has a `needs` key, `[]` included, on one of its Slice records.
func ManifestRecordsNeeds(designDir string) bool {
	planned, _ := ReadPlanned(designDir)
	return stdslices.ContainsFunc(planned, func(e Entry) bool { return e.Needs != nil })
}

var plannedCache = statcache.New(func(p plannedRead) plannedRead {
	p.entries = Clone(p.entries)
	return p
})

type plannedRead struct {
	entries []Entry
	err     string
}

// LoadPlanned is ReadPlanned for an epic loader: the error as text, and none for
// a Design that is not `kind: map`. cached keys the read on the manifest's stat,
// for archived Designs, which the server loads on every request.
func LoadPlanned(designDir string, isMap, cached bool) ([]Entry, string) {
	if !isMap {
		return nil, ""
	}
	read := func() plannedRead {
		entries, err := ReadPlanned(designDir)
		if err != nil {
			return plannedRead{err: err.Error()}
		}
		return plannedRead{entries: entries}
	}
	if cached {
		p := plannedCache.Get(ManifestPath(designDir), read)
		return p.entries, p.err
	}
	p := read()
	return p.entries, p.err
}

// ReadPlanned is the Slice records of the draft manifest of the Design at
// designDir, the only read of that file. It ignores the rest of the manifest. A
// missing manifest has none and no error; any other read error and a parse error
// are returned.
func ReadPlanned(designDir string) ([]Entry, error) {
	if designDir == "" {
		return nil, nil
	}
	data, err := os.ReadFile(ManifestPath(designDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var doc struct {
		Slices []Entry `yaml:"slices"`
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err == nil && len(root.Content) == 1 && root.Content[0].Kind == yaml.SequenceNode {
		return nil, nil // the bare-list form plans no Slices
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", ManifestPath(designDir), err)
	}
	return doc.Slices, nil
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
