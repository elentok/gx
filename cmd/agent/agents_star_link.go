package agent

import (
	"context"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/chatlink"
	"github.com/spf13/cobra"
)

func newAgentsStarLinkCmd(d Deps) *cobra.Command {
	return newAgentsLinkStarCmd(d, "star-link <id> <url>", "star a link of a chat, so it stays first in its list", (*apiclient.Sessions).StarLink)
}

func newAgentsUnstarLinkCmd(d Deps) *cobra.Command {
	return newAgentsLinkStarCmd(d, "unstar-link <id> <url>", "remove the star of a chat's link", (*apiclient.Sessions).UnstarLink)
}

func newAgentsLinkStarCmd(d Deps, use, short string, call func(*apiclient.Sessions, context.Context, chatlink.StarRequest) (wire.SessionResult, error)) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			return runAgentsSessionCall(c.Context(), c.OutOrStdout(), jsonOut, func(ctx context.Context) (wire.SessionResult, error) {
				return call(cl.Sessions, ctx, chatlink.StarRequest{ID: args[0], URL: args[1]})
			})
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}
