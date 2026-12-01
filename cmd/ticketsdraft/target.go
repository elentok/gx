package ticketsdraft

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketspec"
)

// draftTarget is where one draft run and its hand-ins read and write.
type draftTarget struct {
	projectDir, project string
	// epic is the epic the drafted tickets are published into, and base its
	// name without the -impl suffix, which names the Design's map.
	epic, base string
	manifest   string
	// design is true when base is a Design's map, so gx picks the draft folder.
	design bool
}

// resolveDraftTarget places the draft files of epicArg. A Design keeps them in
// the drafts folder of its map; any other run names its manifest itself.
func (d Deps) resolveDraftTarget(cwd, epicArg, manifest string) (draftTarget, error) {
	projectDir, project, name, err := tickets.ResolveEpicTarget(d.Dirs(), cwd, epicArg)
	if err != nil {
		return draftTarget{}, err
	}
	t := draftTarget{
		projectDir: projectDir, project: project, epic: name,
		base: strings.TrimSuffix(name, tickets.ImplEpicSuffix), manifest: manifest,
	}
	if !tickets.LoadEpic(projectDir, t.base).IsMap {
		if manifest == "" {
			return draftTarget{}, fmt.Errorf("%s:%s belongs to no Design: name the manifest with --manifest <manifest.yaml>", project, name)
		}
		return t, nil
	}
	dir := filepath.Join(projectDir, t.base, ticketspec.DraftsDir)
	if manifest != "" {
		return draftTarget{}, fmt.Errorf("%s:%s is a Design, so gx keeps its draft files in %s: drop --manifest", project, t.base, dir)
	}
	t.epic = t.base + tickets.ImplEpicSuffix
	t.design = true
	t.manifest = filepath.Join(dir, ticketspec.DraftManifestName)
	return t, nil
}

func (t draftTarget) dir() string { return filepath.Dir(t.manifest) }
