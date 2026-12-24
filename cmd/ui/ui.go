// Package ui is `gx ui`: what an Agent can ask about a React project's UI.
package ui

import (
	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/cmdbase"
)

// Deps is the runtime context of every command in this package.
type Deps struct {
	cmdbase.Env
}

// New builds `gx ui`.
func New(d Deps) *cobra.Command {
	cmd := &cobra.Command{Use: "ui", Short: "ask about a React project's UI"}
	cmd.AddCommand(newPage(d))
	return cmd
}
