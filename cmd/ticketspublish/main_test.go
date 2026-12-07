package ticketspublish

import (
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
	ticketscmd "github.com/elentok/gx/cmd/tickets"
)

func TestMain(m *testing.M) { cmdtest.Main(m) }

// The shared fixtures live in cmdtest; these keep the tests' short names.
const shapeSections = cmdtest.ShapeSections

func envFor(t *testing.T) []string { return cmdtest.EnvFor(t) }

func writeTicketFile(t *testing.T, path, content string) {
	t.Helper()
	cmdtest.WriteTicketFile(t, path, content)
}

func writeEpicTicket(t *testing.T, scratchDir, epic, filename, content string) string {
	t.Helper()
	return cmdtest.WriteEpicTicket(t, scratchDir, epic, filename, content)
}

func ticketFrontmatter(id, extra string) string { return cmdtest.TicketFrontmatter(id, extra) }

func writeManifest(t *testing.T, dir, content string) string {
	t.Helper()
	return cmdtest.WriteManifest(t, dir, content)
}

func setupEpicAddProject(t *testing.T) (cwd, project string) {
	t.Helper()
	return cmdtest.SetupEpicAddProject(t)
}

func issueNames(t *testing.T, project, epic string) []string {
	t.Helper()
	return cmdtest.IssueNames(t, project, epic)
}

func setupPublish(t *testing.T) (d Deps, project, manifest string) {
	t.Helper()
	env, project, manifest := cmdtest.SetupPublish(t)
	return Deps{Env: env, CommandTree: cmdtest.FakeTree}, project, manifest
}

// execute runs args against `gx tickets` built from the core verbs and publish.
func execute(t *testing.T, args []string, d Deps) error {
	t.Helper()
	return cmdtest.Run(t, d.Env, args, ticketscmd.New(ticketscmd.Deps{Env: d.Env}, New(d)))
}
