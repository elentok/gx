// Package mock is `gx mock`: the verbs on stored mock files.
package mock

import (
	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/mockcapture"
)

// Deps is the runtime context of every command in this package.
type Deps struct {
	cmdbase.Env
	// Run runs playwright-cli; nil means the real one.
	Run mockcapture.Runner
}

// New builds `gx mock`.
func New(d Deps) *cobra.Command {
	cmd := &cobra.Command{Use: "mock", Short: "work with stored mock files"}
	cmd.AddCommand(newSave(d), newShot(d), newLook(d))
	return cmd
}
