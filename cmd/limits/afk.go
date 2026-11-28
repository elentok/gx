package limits

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/wire"
)

// NewAFK builds `gx afk`.
func NewAFK(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:       "afk [on|off]",
		Short:     "toggle or set AFK mode: session banners also go to chat (asks the server)",
		Args:      cobra.MatchAll(cobra.MaximumNArgs(1), cobra.OnlyValidArgs),
		ValidArgs: []string{"on", "off"},
		RunE: func(c *cobra.Command, args []string) error {
			return runAFK(c.Context(), d.Dial(), c.OutOrStdout(), jsonOut, args)
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}

// runAFK sets AFK mode; no args toggles.
func runAFK(ctx context.Context, dial func() (*apiclient.Client, error), w io.Writer, jsonOut bool, args []string) error {
	var on *bool
	if len(args) == 1 {
		v := args[0] == "on"
		on = &v
	}
	return runServerWrite(ctx, dial, w, jsonOut,
		func(ctx context.Context, cl *apiclient.Client) (wire.AFKResult, error) {
			return cl.Sessions.SetAFK(ctx, on)
		},
		func(r *wire.AFKResult) (*bool, *string, *string) { return &r.Refused, &r.Reason, &r.Message },
		func(w io.Writer, r wire.AFKResult) error {
			state := "off"
			if r.AFK {
				state = "on"
			}
			_, err := fmt.Fprintf(w, "afk %s\n", state)
			return err
		})
}
