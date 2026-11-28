package ticketsreview

import (
	"bytes"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"

	"github.com/spf13/cobra"
)

func TestMain(m *testing.M) { cmdtest.Main(m) }

// runIn runs `gx <args>` with cwd as the working directory, under a `tickets`
// parent that holds only review-bundle, and returns stdout.
func runIn(t *testing.T, cwd string, args ...string) (string, error) {
	t.Helper()
	var stdout bytes.Buffer
	d := Deps{Env: cmdbase.Env{
		Stdout: &stdout,
		Stderr: &bytes.Buffer{},
		Getwd:  func() (string, error) { return cwd, nil },
		Env:    cmdtest.EnvFor(t),
	}}
	tickets := &cobra.Command{Use: "tickets"}
	tickets.AddCommand(New(d))
	err := cmdtest.Run(t, d.Env, args, tickets)
	return stdout.String(), err
}
