// Package judgemcp is `gx judge-mcp`: the stdio MCP server that gives a Judge
// its gx tools. It saves nothing and forwards every call to the server.
package judgemcp

import (
	"errors"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/spf13/cobra"
)

// Deps is the runtime context of the command.
type Deps struct {
	cmdbase.Env
}

// New builds the hidden `gx judge-mcp`.
func New(Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "judge-mcp --judge <addr> --follow-up <addr> --socket <path>",
		Short: "serve a Judge's gx tools over stdio MCP (started by the Judge's launch)",
		Long: `Serve a Judge's gx tools over stdio MCP.

Codex gives an MCP server only a short environment, so the server's socket is an
argument: the launch passes it.`,
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return errors.New("judge-mcp does not serve its tools yet")
		},
	}
	for _, f := range []struct{ name, usage string }{
		{"judge", "the Judge's address"},
		{"follow-up", "the address of the follow-up the Judge is bound to"},
		{"socket", "the gx server's socket"},
	} {
		cmd.Flags().String(f.name, "", f.usage)
		_ = cmd.MarkFlagRequired(f.name)
	}
	return cmd
}
