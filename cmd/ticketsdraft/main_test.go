package ticketsdraft_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	ticketscmd "github.com/elentok/gx/cmd/tickets"
	"github.com/elentok/gx/cmd/ticketsflow"
	"github.com/elentok/gx/testutil"
)

func TestMain(m *testing.M) { cmdtest.Main(m) }

// draftSetupProject is a registered project "mine" with a three-ticket publish
// manifest, whose folder the test also uses for its plan.
func draftSetupProject(t *testing.T) (d ticketsflow.Deps, project, manifest string) {
	t.Helper()
	env := cmdtest.EnvFor(t)
	repo := testutil.TempRepo(t)
	project = cmdtest.AddProject(t, cmdtest.IsolateTicketStore(t), "mine", repo)
	d = ticketsflow.Deps{
		Env:         cmdbase.Env{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}, Getwd: func() (string, error) { return repo, nil }, Env: env},
		CommandTree: fakeTree,
	}
	dir := t.TempDir()
	var rows strings.Builder
	for _, n := range []string{"a", "b", "c"} {
		testutil.WriteFile(t, dir, n+".md", "# "+n+"\n\n## Test seams\n\nnone — covered elsewhere\n\n## Where to look\n\nnowhere\n")
		rows.WriteString("- {slug: " + n + ", type: implement, body: " + n + ".md}\n")
	}
	testutil.WriteFile(t, dir, "manifest.yaml", rows.String())
	return d, project, filepath.Join(dir, "manifest.yaml")
}

// fakeTree is the small command tree the claim lint checks claims against.
func fakeTree() *cobra.Command {
	root := &cobra.Command{Use: "gx"}
	brief := &cobra.Command{Use: "brief", ValidArgs: []string{"go-test"}, DisableFlagParsing: true}
	tk := &cobra.Command{Use: "tickets"}
	tk.AddCommand(&cobra.Command{Use: "publish"})
	root.AddCommand(tk, brief)
	return root
}

// execute runs args against `gx tickets` with the flow verbs, as root does.
func execute(t *testing.T, args []string, d ticketsflow.Deps) error {
	t.Helper()
	return cmdtest.Run(t, d.Env, args, ticketscmd.New(ticketscmd.Deps{Env: d.Env}, ticketsflow.Commands(d)...))
}

func publishOut(d ticketsflow.Deps) string { return d.Stdout.(*bytes.Buffer).String() }

func readManifestFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
