package tickets

import (
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/tickets/mockrun"

	"github.com/spf13/cobra"
)

func newTicketsMockCheckCmd(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "check <addr|path>",
		Short: "run the screen check of a ticket's ## Mock check and record the results",
		Long: "Builds this worktree's web app, opens each listed web state on a fresh fixture,\n" +
			"compares it with the mock and records a pass or a fail per part, with the\n" +
			"pictures of a state that differs. A state that does not open is recorded\n" +
			"unchecked and the exit code is 1. Terminal mocks are not run here: use\n" +
			"`gx tickets mock add --terminal`.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			path, err := ticketref.ResolveWriteRef(d.dirs(), d.Getwd, args[0])
			if err != nil {
				return err
			}
			cwd, err := d.Getwd()
			if err != nil {
				return err
			}
			root, err := git.Toplevel(cwd)
			if err != nil {
				return err
			}
			var cfg config.Config
			if d.LoadConfig != nil {
				if cfg, err = d.LoadConfig(); err != nil {
					return err
				}
			}
			env := mockcapture.LaunchEnv(d.Env.Env, cfg, root)
			// The fixture and the build have their own process groups, so an
			// interrupt does not reach them: cancel instead of dying.
			ctx, stop := signal.NotifyContext(c.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			runErr := mockrun.Run(ctx, mockrun.Options{
				TicketPath: path, ProjectDir: filepath.Dir(filepath.Dir(filepath.Dir(path))),
				Browser:  mockcapture.Browser{Env: env, Dir: root},
				Approved: mockapprovals.Approver(path), Out: c.OutOrStdout(),
			}, mockrun.Real(env, c.ErrOrStderr()))
			// Ping after a failed run too: finished states are already written.
			if err := PingAndPrintTicketRef(d.Env, path, false, c.OutOrStdout()); runErr == nil {
				return err
			}
			return runErr
		},
	}
}
