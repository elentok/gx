package serverapi

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/server/wire/followuplist"
	"github.com/spf13/cobra"
)

// newServerFollowUpsCmd is `gx server follow-ups`, the list the web UI's
// Follow-ups page shows.
func newServerFollowUpsCmd(d Deps) *cobra.Command {
	var jsonOut bool
	var q followuplist.FollowUpQuery
	cmd := &cobra.Command{
		Use:   "follow-ups",
		Short: "list the open follow-ups by where their judge stands, and the decided ones",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return cmdbase.ServerRead(d.Dial(), c.Context(), jsonOut, c.OutOrStdout(),
				func(ctx context.Context, cl *apiclient.Client) (followuplist.FollowUpList, error) {
					return cl.Reads.FollowUps(ctx, q)
				},
				printFollowUps)
		},
	}
	f := cmd.Flags()
	f.StringArrayVar(&q.Projects, "project", nil, "only this project (repeatable)")
	f.StringVar(&q.Text, "text", "", "only follow-ups whose title or number contains this, ignoring case")
	f.IntVar(&q.Limit, "limit", followuplist.FollowUpDefaultLimit, "the number of results to list")
	f.BoolVar(&jsonOut, "json", false, "emit structured JSON instead of human-readable text")
	return cmd
}

// printFollowUps writes one line per follow-up: address, state or outcome, title.
func printFollowUps(w io.Writer, l followuplist.FollowUpList) error {
	line := func(addr, what, title string) error {
		// A title's own line break or tab would break the one-line-per-row shape.
		_, err := fmt.Fprintf(w, "%s\t%s\t%s\n", addr, what, strings.Join(strings.Fields(title), " "))
		return err
	}
	for _, g := range [][]followuplist.FollowUpRow{l.Asking, l.Failed, l.Judging, l.Waiting} {
		for _, r := range g {
			if err := line(r.Address, string(r.State), r.Title); err != nil {
				return err
			}
		}
	}
	for _, r := range l.Results {
		if err := line(r.Address, string(r.Outcome), r.Title); err != nil {
			return err
		}
	}
	return nil
}
