// Package ticketsvalidate builds `gx tickets validate`.
package ticketsvalidate

import (
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/tickets/ticketspec"

	"github.com/spf13/cobra"
)

// Deps is `gx tickets validate`'s dependencies: just the shared env.
type Deps struct {
	cmdbase.Env
}

// New builds `gx tickets validate`.
func New(d Deps) *cobra.Command {
	var validateAll, allowFileOverlap bool
	cmd := &cobra.Command{
		Use:   "validate <addr|path> | --all",
		Short: "validate a ticket and its whole project, by address or file path; --all walks the store",
		Args: func(c *cobra.Command, args []string) error {
			if validateAll {
				return cobra.NoArgs(c, args)
			}
			return cobra.ExactArgs(1)(c, args)
		},
		RunE: func(c *cobra.Command, args []string) error {
			if validateAll {
				cfg, err := d.Dirs().Load()
				if err != nil {
					return err
				}
				return runTicketsValidateAll(cfg.TicketStore.Path, c.OutOrStdout(), c.ErrOrStderr())
			}
			path, err := ticketref.ResolveTicketRef(d.Dirs(), d.Getwd, args[0])
			if err != nil {
				return err
			}
			return runTicketsValidate(path, allowFileOverlap, c.OutOrStdout(), c.ErrOrStderr())
		},
	}
	cmd.Flags().BoolVar(&validateAll, "all", false, "validate every project in the ticket store")
	cmd.Flags().BoolVar(&allowFileOverlap, ticketspec.AllowFileOverlapFlag, false, "pass a ticket that names the same file as one it isn't chained to, in ## Where to look or ## Test seams (--all never checks this)")
	return cmd
}
