// Package presentations is `gx server presentations`.
package presentations

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/cmdbase"
)

// NewCmd builds `gx server presentations`.
func NewCmd(d cmdbase.Env) *cobra.Command {
	cmd := &cobra.Command{Use: "presentations", Short: "call the server about presentations"}
	var jsonOut bool
	changed := &cobra.Command{
		Use:   "changed",
		Short: "tell the server the docs folder changed so it commits at once",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			ctx := c.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			if err := cl.Presentations.Changed(ctx); err != nil {
				return fmt.Errorf("server ping failed: %w", err)
			}
			if jsonOut {
				ack := map[string]bool{"committed": true}
				return cmdbase.WriteStamped(c.OutOrStdout(), ack, cmdbase.ViaServer, cmdbase.CallerActor(os.Getwd))
			}
			return nil
		},
	}
	changed.Flags().BoolVar(&jsonOut, "json", false, "emit the acknowledgement as JSON")
	cmd.AddCommand(changed)
	return cmd
}
