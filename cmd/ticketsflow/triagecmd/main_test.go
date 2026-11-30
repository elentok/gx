package triagecmd_test

import (
	"bytes"
	"io"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	ticketscmd "github.com/elentok/gx/cmd/tickets"
	"github.com/elentok/gx/cmd/ticketsflow"
)

func TestMain(m *testing.M) { cmdtest.Main(m) }

// testDeps builds the flow verbs' deps over the test's isolated env.
func testDeps(t *testing.T, stdout, stderr io.Writer, getwd func() (string, error)) ticketsflow.Deps {
	t.Helper()
	return ticketsflow.Deps{Env: cmdbase.Env{Stdout: stdout, Stderr: stderr, Getwd: getwd, Env: cmdtest.EnvFor(t)}}
}

// execute runs args against `gx tickets` built from the core verbs plus d's
// flow verbs.
func execute(t *testing.T, args []string, d ticketsflow.Deps) error {
	t.Helper()
	return cmdtest.Run(t, d.Env, args, ticketscmd.New(ticketscmd.Deps{Env: d.Env}, ticketsflow.Commands(d)...))
}

// runIn runs `gx <args>` with cwd as the working directory and returns stdout.
func runIn(t *testing.T, cwd string, args ...string) (string, error) {
	t.Helper()
	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), func() (string, error) { return cwd, nil })
	err := execute(t, args, d)
	return stdout.String(), err
}

// mustRun is runIn that fails the test on error.
func mustRun(t *testing.T, cwd string, args ...string) string {
	t.Helper()
	out, err := runIn(t, cwd, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
