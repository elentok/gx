package ticketsflow

import (
	"context"
	"fmt"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/server/wire"

	"github.com/spf13/cobra"
)

// newTicketsFollowUpUrgentCmds builds the agents' verbs for the urgent mark of
// an existing follow-up. The server owns the rules, so both need it running.
func newTicketsFollowUpUrgentCmds(d Deps) []*cobra.Command {
	var reason string
	var jsonOut bool
	run := func(c *cobra.Command, address string, urgent bool) error {
		return cmdbase.ServerQueueWrite(d.Dial(), c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (wire.QueueResult, error) {
			res, err := cl.Judges.SetFollowUpUrgentAsAgent(ctx, address, urgent, reason)
			if err == nil && !jsonOut && !res.Refused && res.Message != "" {
				_, err = fmt.Fprintf(c.OutOrStdout(), "%s; the mark is left as it is\n", res.Message)
			}
			return res, err
		})
	}
	mark := &cobra.Command{
		Use:   "urgent <follow-up>",
		Short: "mark an open follow-up urgent, with --reason",
		Long: "Mark an open follow-up urgent as an agent, with a one-line --reason.\n\n" +
			"An already urgent follow-up keeps its first mark. The mark is refused after the Person\n" +
			"turned it off (turned-off-by-person), and then only the web \"Mark urgent\" button turns it on.\n" +
			"Also refused: reason-required, closed, judging, not-follow-up.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error { return run(c, args[0], true) },
	}
	mark.Flags().StringVar(&reason, "reason", "", "one line on why it is urgent (required)")
	unmark := &cobra.Command{
		Use:   "not-urgent <follow-up>",
		Short: "turn a follow-up's urgent mark off, at the Person's request",
		Long: "Turn the urgent mark of an open follow-up off, only when the Person asks. It records\n" +
			"\"turned off by the Person\", so no agent can mark it urgent again.\n" +
			"Refused: closed, judging, not-follow-up.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error { return run(c, args[0], false) },
	}
	cmds := []*cobra.Command{mark, unmark}
	for _, c := range cmds {
		c.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	}
	return cmds
}
