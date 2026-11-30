package ticketsmove

import (
	"bytes"
	"io"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/spf13/cobra"
)

func TestMain(m *testing.M) { cmdtest.Main(m) }

func testEnv(t *testing.T, stdout, stderr io.Writer, getwd func() (string, error)) cmdbase.Env {
	t.Helper()
	return cmdbase.Env{Stdout: stdout, Stderr: stderr, Getwd: getwd, Env: cmdtest.EnvFor(t)}
}

// execute runs args (starting with "tickets") under a `tickets` parent that
// holds only the move and close commands.
func execute(t *testing.T, args []string, env cmdbase.Env) error {
	t.Helper()
	tickets := &cobra.Command{Use: "tickets"}
	tickets.AddCommand(NewMoveCmd(env), NewCloseCmd(env))
	return cmdtest.Run(t, env, args, tickets)
}

// runIn runs `gx <args>` with cwd as the working directory and returns stdout.
func runIn(t *testing.T, cwd string, args ...string) (string, error) {
	t.Helper()
	var stdout bytes.Buffer
	env := testEnv(t, &stdout, bytes.NewBuffer(nil), func() (string, error) { return cwd, nil })
	err := execute(t, args, env)
	return stdout.String(), err
}
