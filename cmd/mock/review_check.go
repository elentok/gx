package mock

import (
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/server/mockreview"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockrun"
)

// newReviewCheck is what the server runs in the build of a gx checkout (see
// mockreview.ChildArgs). The server passes the check's env as the process env.
func newReviewCheck(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:    mockreview.ChildCommand + " <epic dir> <worktree> <result file>",
		Short:  "run the server's mock review check of an epic",
		Args:   cobra.ExactArgs(3),
		Hidden: true,
		RunE: func(c *cobra.Command, args []string) error {
			ctx, stop := signal.NotifyContext(c.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			browser := mockcapture.Browser{Dir: args[1], Env: d.Env.Env}
			result := mockreview.Check(ctx, tickets.LoadEpicAt(args[0]), browser, io.Discard, mockrun.Real(d.Env.Env, io.Discard))
			// A stopped check says nothing about the build.
			if err := ctx.Err(); err != nil {
				return err
			}
			return mockreview.WriteResult(args[2], result)
		},
	}
}
