package migrations

import (
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/tokenledger"
)

// CodexEvidence maps the root thread id of each gx Codex session the projects
// at roots record to its group. A session whose data names no group is left
// out, so its rollout stays Other until later evidence shows up.
func CodexEvidence(dirs config.Dirs, roots []string) (map[string]string, error) {
	out := map[string]string{}
	for _, root := range roots {
		if _, err := config.ReadProjectFile(root); err != nil {
			continue
		}
		attr, err := Attribute(dirs, root)
		if err != nil {
			// Another project's broken tickets must not fail this project's run.
			continue
		}
		for id, e := range attr.entries {
			if e.harness != string(harness.Codex) {
				continue
			}
			if g := attr.Of(id).Group; g != "" && g != tokenledger.GroupOther {
				out[id] = g
			}
		}
	}
	return out, nil
}
