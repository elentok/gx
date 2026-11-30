package epicverbs

import (
	"bytes"
	"testing"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/server/servertest"
)

func TestMain(m *testing.M) { cmdtest.Main(m) }

// serverParent is `gx server` with the epics verb as its child, the path a user
// types.
func serverParent(d cmdbase.Env) *cobra.Command {
	server := &cobra.Command{Use: "server"}
	server.AddCommand(NewCmd(d))
	return server
}

// execute runs args (starting with "server") against serverParent(d).
func execute(t *testing.T, args []string, d cmdbase.Env) error {
	t.Helper()
	return cmdtest.Run(t, d, args, serverParent(d))
}

func runServer(t *testing.T, h *servertest.Harness, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	d := cmdbase.Env{
		Stdout:    &out,
		NewClient: func() (*apiclient.Client, error) { return h.Client, nil },
	}
	err := execute(t, append([]string{"server"}, args...), d)
	return out.String(), err
}
