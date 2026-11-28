package serverapi

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/server/wire"
)

// NewBlockCmd is `gx tickets block`: an agent's report that a sibling ticket
// blocks the one it claimed. It never starts the server.
func NewBlockCmd(d Deps) *cobra.Command {
	var on string
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "block <project:epic/NN>",
		Short: "report that another ticket blocks a claimed one",
		Long: `Report that another ticket of the same epic blocks a claimed ticket.

Only a live iteration with no commit and a clean worktree can report it. After
a success the agent must end its turn.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			err := cmdbase.ServerQueueWrite(d.Dial(), c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (wire.QueueResult, error) {
				return cl.Tickets.Block(ctx, args[0], on)
			})
			if err != nil || jsonOut {
				return err
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "recorded: %s is blocked on %s; end your turn now\n", args[0], on)
			return err
		},
	}
	cmd.Flags().StringVar(&on, "on", "", "the address of the blocking ticket")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}
