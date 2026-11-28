package ticketsvalidate

import (
	"bytes"
	"io"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/spf13/cobra"
)

func TestMain(m *testing.M) { cmdtest.Main(m) }

func testDeps(t *testing.T, stdout, stderr io.Writer, getwd func() (string, error)) Deps {
	t.Helper()
	return Deps{Env: cmdbase.Env{Stdout: stdout, Stderr: stderr, Getwd: getwd, Env: cmdtest.EnvFor(t)}}
}

// execute runs args (starting with "tickets", "validate") under a `tickets`
// parent that holds only the validate command.
func execute(t *testing.T, args []string, d Deps) error {
	t.Helper()
	tickets := &cobra.Command{Use: "tickets"}
	tickets.AddCommand(New(d))
	return cmdtest.Run(t, d.Env, args, tickets)
}

// runIn runs `gx <args>` with cwd as the working directory and returns stdout.
func runIn(t *testing.T, cwd string, args ...string) (string, error) {
	t.Helper()
	var stdout bytes.Buffer
	d := testDeps(t, &stdout, bytes.NewBuffer(nil), func() (string, error) { return cwd, nil })
	err := execute(t, args, d)
	return stdout.String(), err
}
