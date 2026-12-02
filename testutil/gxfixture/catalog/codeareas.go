package catalog

import (
	"os"
	"path/filepath"

	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketspec"
)

func init() {
	Scenarios["code-areas"] = codeAreasScenario()
}

// codeAreasScenario holds two reviewed Designs, one map with a code areas
// section and one without, so a plan can be drafted and published for each.
// The area's files must exist in the fixture repo, or `draft` reports a miss.
func codeAreasScenario() scenario {
	const areas, plain = "areas-epic", "no-areas-epic"
	meta := "status: open\nkind: map\ndesign_step: " + string(tickets.StepCreateTickets) + "\n"
	return scenario{
		Epics: []epic{{Project: project, Name: areas}, {Project: project, Name: plain}},
		EpicMeta: map[string]string{
			project + ":" + areas: meta,
			project + ":" + plain: meta,
		},
		GitSetup: func(git spec.Git, repo string) error {
			if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# demo\n"), 0o644); err != nil {
				return err
			}
			if err := git(repo, "add", "README.md"); err != nil {
				return err
			}
			return git(repo, "commit", "-m", "readme")
		},
		EpicBody: map[string]string{
			project + ":" + areas: "\n# " + areas + "\n\n## " + ticketspec.CodeAreasHeading +
				"\n\n### Readme area\n\n- Stories: 1\n- Files: `README.md`\n- Test helpers: none\n",
			project + ":" + plain: "\n# " + plain + "\n",
		},
	}
}
