package agent

import (
	"github.com/elentok/gx/server/wire/initiative"
	"github.com/spf13/cobra"
)

func newAgentsStartInitiativeCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "start-initiative <project:slug>",
		Short: "start the /gx-initiative session of an unshaped Initiative (returns the running one if there is one)",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			res, err := cl.Sessions.StartInitiative(ctxOrBackground(c.Context()), initiative.StartSessionRequest{Address: args[0]})
			return printSessionResult(c.OutOrStdout(), jsonOut, res, err)
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}
