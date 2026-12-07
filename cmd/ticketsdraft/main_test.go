package ticketsdraft

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	ticketscmd "github.com/elentok/gx/cmd/tickets"
	"github.com/elentok/gx/cmd/ticketsflow"
	"github.com/elentok/gx/cmd/ticketspublish"
	"github.com/elentok/gx/cmd/ticketsvalidate"

	"github.com/spf13/cobra"
)

func TestMain(m *testing.M) { cmdtest.Main(m) }

// setupProject returns Deps whose working directory is the repo of a temporary
// store project "mine".
func setupProject(t *testing.T) Deps {
	t.Helper()
	cwd, _ := cmdtest.SetupEpicAddProject(t)
	return Deps{Env: cmdbase.Env{
		Stdout: io.Discard, Stderr: io.Discard,
		Getwd: func() (string, error) { return cwd, nil },
		Env:   cmdtest.EnvFor(t),
	}}
}

// execute runs args against `gx tickets` built from the core verbs, the flow,
// publish and validate verbs (some tests chain them with draft) and the draft
// verb.
func execute(t *testing.T, args []string, d Deps) error {
	t.Helper()
	tree := func() *cobra.Command { return &cobra.Command{Use: "gx"} }
	flow := ticketsflow.Commands(ticketsflow.Deps{Env: d.Env, CommandTree: tree})
	publish := ticketspublish.New(ticketspublish.Deps{Env: d.Env, CommandTree: tree})
	validate := ticketsvalidate.New(ticketsvalidate.Deps{Env: d.Env})
	return cmdtest.Run(t, d.Env, args, ticketscmd.New(ticketscmd.Deps{Env: d.Env}, append(flow, publish, validate, New(d))...))
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

const verifySpec = "## User Stories\n\n" +
	"1. As an agent, I want a, so that b.\n\n" +
	"## Verification\n\n" +
	"1. Run `go test`.\n\n" +
	"## Out of Scope\n\n- Nothing.\n"

// verifySetup adds what `verify-plan` reads: docs/specs/demo.md and a one-story
// plan. It returns a scratch dir and the plan path.
func verifySetup(t *testing.T) (d Deps, dir, planPath string) {
	t.Helper()
	d = setupProject(t)
	cwd, _ := d.Getwd()
	for _, sub := range []string{"docs/specs", "testutil/gxfixture"} {
		if err := os.MkdirAll(filepath.Join(cwd, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	dir = t.TempDir()
	planPath = filepath.Join(dir, "plan.yaml")
	for path, content := range map[string]string{
		filepath.Join(cwd, "docs", "specs", "demo.md"): verifySpec,
		planPath: "scenario: demo\nstories:\n  - story: 1\n    cli_checks: 1\n",
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return d, dir, planPath
}

func draftOut(t *testing.T, d Deps, plan, manifest string) (string, error) {
	t.Helper()
	var buf bytes.Buffer
	d.Env.Stdout = &buf
	err := execute(t, []string{"tickets", "draft", "mine:demo-impl", "--plan", plan, "--manifest", manifest}, d)
	return buf.String(), err
}
