package serverapi

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/agentsession"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/mockapprove"
)

// NewMockApproveCmd is `gx tickets mock-approve`: a known difference of a mock
// state approved before the build, backed by a closed ticket or a spec heading.
// It never starts the server.
func NewMockApproveCmd(d Deps) *cobra.Command {
	var req mockapprove.Request
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "mock-approve <project:epic/NN>",
		Short: "approve a known mock difference before the build",
		Long: `Approve one known difference between a mock and the build, citing a closed
ticket or a spec heading. gx checks that the citation exists, not what it says.
A ticket with a running agent cannot be approved.

With --question N, the Person's approving answer to question N backs the
approval instead: no field or citation flags are needed. Add --remove-unit to
remove the unit the question names. Only a web or TUI answer counts.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			addr, err := ticketref.FullAddress(d.Env, args[0])
			if err != nil {
				return err
			}
			req.Address = addr
			// ErrNone and ErrAmbiguous leave the id empty: the server then cannot tell.
			if s, err := agentsession.Detect(agentsession.Source{Getenv: d.Getenv}); err == nil {
				req.CallerSession = s.ID
			}
			err = cmdbase.ServerQueueWrite(d.Dial(), c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (wire.QueueResult, error) {
				return cl.Tickets.MockApprove(ctx, req)
			})
			if err != nil || jsonOut {
				return err
			}
			switch {
			case req.RemoveUnit:
				_, err = fmt.Fprintf(c.OutOrStdout(), "removed the unit of question %d from %s\n", req.Question, addr)
			case req.Question != 0:
				_, err = fmt.Fprintf(c.OutOrStdout(), "approved the difference of question %d on %s\n", req.Question, addr)
			default:
				_, err = fmt.Fprintf(c.OutOrStdout(), "approved: %s | %s | %s on %s\n", req.State, req.Part, req.Property, addr)
			}
			return err
		},
	}
	f := cmd.Flags()
	f.StringVar(&req.Mock, "mock", "", "the mock file")
	f.StringVar(&req.State, "state", "", "the mock state")
	f.StringVar(&req.Part, "part", "", "the mock part (its data-mock-part name)")
	f.StringVar(&req.Property, "property", "", "the property that differs")
	f.StringVar(&req.CiteTicket, "cite-ticket", "", "the address of a closed ticket backing the approval")
	f.StringVar(&req.CiteSpec, "cite-spec", "", "a spec file under the project (with --cite-heading)")
	f.StringVar(&req.CiteHeading, "cite-heading", "", "a heading of the spec file")
	f.IntVar(&req.Question, "question", 0, "the sequence number of a question the Person approved (replaces the field and citation flags)")
	f.BoolVar(&req.RemoveUnit, "remove-unit", false, "with --question: remove the unit the question names from the ticket's ## Mock check")
	f.BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	return cmd
}
