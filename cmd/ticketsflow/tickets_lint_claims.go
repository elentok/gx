package ticketsflow

import (
	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/claimlint"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketref"
)

func newTicketsLintClaimsCmd(d Deps) *cobra.Command {
	var manifest string
	c := &cobra.Command{
		Use:   "lint-claims <project:epic> [--manifest <file>]",
		Short: "check that the commands, paths, tests and flows a ticket quotes exist",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cwd, err := d.Getwd()
			if err != nil {
				return err
			}
			co, err := claimlint.CheckoutAt(cwd)
			if err != nil {
				return err
			}
			report, err := claimlint.LintEpic(d.CommandTree(), co, ticketref.ResolveEpicArg(d.dirs(), args[0], cwd), manifest, nil, c.OutOrStdout())
			if err != nil {
				return err
			}
			if report.Refused() {
				return &cmdbase.ExitError{Code: 1}
			}
			return nil
		},
	}
	c.Flags().StringVar(&manifest, "manifest", "", "lint the tickets of this publish manifest instead of the epic's")
	return c
}
