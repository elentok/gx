package tickets

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/selfbuild"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockrun"

	"github.com/spf13/cobra"
)

// mockStatesHelp is shared by the commands that work on a ticket's states.
const mockStatesHelp = "The states depend on the ticket type. An implement ticket covers its own\n" +
	"## Mock check. A verify ticket with ## Stories covers only the states of its\n" +
	"`Mock states:` lines. A verify ticket without it and a mock review ticket\n" +
	"cover every state that an implement ticket of the epic lists."

// mockBuildLogHelp is shared by the commands that build the web app.
const mockBuildLogHelp = "The install and build output goes to a new log file for each run, in the\n" +
	"brief folder of the gx data directory. The command prints its path, and for a\n" +
	"failed step only its error lines."

func newTicketsMockCheckCmd(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "check <addr|path>",
		Short: "run the screen check of a ticket's ## Mock check and record the results",
		Long: "Builds this worktree's web app, opens each listed web state on a fresh fixture,\n" +
			"compares it with the mock and records a pass or a fail per part, with the\n" +
			"pictures of a state that differs. A state that does not open is recorded\n" +
			"unchecked and the exit code is 1. A part the mock cannot show (it lacks,\n" +
			"hides or doubles it) is recorded unchecked and does not change the exit\n" +
			"code. A part or a state the Person removed is skipped. Terminal mocks are not run here: use\n" +
			"`gx tickets mock add --terminal`.\n\n" +
			"Under each state that did not pass, the failed and unchecked parts are listed\n" +
			"with their picture paths.\n\n" + mockStatesHelp +
			" A listed state that no implement ticket\n" +
			"builds is named, the other states run, and the exit code is 1.\n\n" + mockBuildLogHelp +
			"\n\n" + selfbuild.Help,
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
			dataDir, err := d.dirs().DataDir()
			if err != nil {
				return err
			}
			// The fixture and the build have their own process groups, so an
			// interrupt does not reach them: cancel instead of dying.
			ctx, stop := signal.NotifyContext(c.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			runErr := mockrun.Run(ctx, mockrun.Options{
				TicketPath: path, ProjectDir: tickets.ProjectDirOf(path),
				Browser:  mockcapture.Browser{Env: env, Dir: root},
				Approved: mockapprovals.Approver(path), Out: c.OutOrStdout(),
			}, mockrun.Logged(env, dataDir, c.OutOrStdout()))
			// Ping after a failed run too: finished states are already written.
			if err := PingAndPrintTicketRef(d.Env, path, false, c.OutOrStdout()); runErr == nil {
				return err
			}
			return runErr
		},
	}
}
