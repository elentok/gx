package judges

import (
	"slices"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/candidates"
)

// waitsOnSource reports whether a source epic of a follow-up (project:epic refs)
// still holds code that is not on trunk. It waits for all of them. An epic that
// is no longer loaded was archived, and a project whose file cannot be read
// counts as having no git, so neither holds the judge back.
func waitsOnSource(projects Projects, loaded map[string][]tickets.Epic, sources []string) bool {
	return slices.ContainsFunc(sources, func(ref string) bool {
		project, name, ok := tickets.ParseEpicAddress(ref)
		if !ok {
			return false
		}
		for dir, epics := range loaded {
			if tickets.ProjectName(dir) != project {
				continue
			}
			i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == name })
			if i < 0 {
				return false
			}
			pf, err := projects.ProjectFile(dir)
			return err == nil && candidates.BlocksSourced(epics[i], noGit(pf))
		}
		return false
	})
}
