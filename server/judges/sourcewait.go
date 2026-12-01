package judges

import (
	"slices"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/candidates"
)

// waitsOnSource reports whether a source epic of a follow-up (project:epic refs)
// still holds code that is not on trunk. It waits for all of them.
func waitsOnSource(projects Projects, loaded map[string][]tickets.Epic, sources []string) bool {
	return len(blockingSources(projects, loaded, sources)) > 0
}

// WaitingOn lists the source epics (project:epic refs) that still hold the judge
// of a follow-up back, by the rule the scan uses.
func WaitingOn(projects Projects, loaded map[string][]tickets.Epic, sources []string) []string {
	return blockingSources(projects, loaded, sources)
}

// blockingSources returns the refs of sources whose epic still holds code that
// is not on trunk. An epic that is no longer loaded was archived, and a project
// whose file cannot be read counts as having no git, so neither holds the judge
// back.
func blockingSources(projects Projects, loaded map[string][]tickets.Epic, sources []string) []string {
	var out []string
	for _, ref := range sources {
		project, name, ok := tickets.ParseEpicAddress(ref)
		if !ok {
			continue
		}
		for dir, epics := range loaded {
			if tickets.ProjectName(dir) != project {
				continue
			}
			if i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == name }); i >= 0 {
				pf, err := projects.ProjectFile(dir)
				if err == nil && candidates.BlocksSourced(epics[i], noGit(pf)) {
					out = append(out, ref)
				}
			}
			break
		}
	}
	return out
}
