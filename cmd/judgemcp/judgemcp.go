// Package judgemcp is `gx judge-mcp`: the stdio MCP server that gives a Judge
// its gx tools. It saves nothing and forwards every call to the server.
package judgemcp

import (
	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/spf13/cobra"
)

// Deps is the runtime context of the command.
type Deps struct {
	cmdbase.Env
}

// New builds the hidden `gx judge-mcp`.
func New(d Deps) *cobra.Command {
	var judge, followUp, socket string
	cmd := &cobra.Command{
		Use:   "judge-mcp --judge <addr> --follow-up <addr> --socket <path>",
		Short: "serve a Judge's gx tools over stdio MCP (started by the Judge's launch)",
		Long: `Serve a Judge's gx tools over stdio MCP.

Codex gives an MCP server only a short environment, so the server's socket is an
argument: the launch passes it.`,
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s := &session{judges: apiclient.New(socket).Judges, judge: judge, followUp: followUp}
			return s.serve(cmd.Context(), d.Stdin, d.Stdout)
		},
	}
	for _, f := range []struct {
		value       *string
		name, usage string
	}{
		{&judge, "judge", "the Judge's address"},
		{&followUp, "follow-up", "the address of the follow-up the Judge is bound to"},
		{&socket, "socket", "the gx server's socket"},
	} {
		cmd.Flags().StringVar(f.value, f.name, "", f.usage)
		_ = cmd.MarkFlagRequired(f.name)
	}
	return cmd
}
