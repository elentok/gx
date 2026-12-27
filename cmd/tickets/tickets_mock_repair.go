package tickets

import (
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockrun"

	"github.com/spf13/cobra"
)

func newTicketsMockRepairCmd(d Deps) *cobra.Command {
	var mock, state string
	var proofs []string
	cmd := &cobra.Command{
		Use:   "repair <addr|path> --mock <file> --state <s> --proof '<state> | <part> | <property>=<proof>'",
		Short: "take one mock state again from the built page, with a proof per difference",
		Long: "Builds this worktree's web app and replaces one state of the stored mock with the\n" +
			"built page. It compares the whole stored state with the build, and every difference\n" +
			"that it finds, on a part the ticket lists or not, needs a --proof of one of these\n" +
			"forms:\n\n" +
			"  commit <sha>                a commit that is on the main branch, changes webui/src,\n" +
			"                              is in this build, is newer than the stored state and\n" +
			"                              is not of this epic\n" +
			"  question <seq>              a card on this ticket that the Person answered from the\n" +
			"                              web or the TUI (\"Huh?\" does not count)\n" +
			"  ticket <project:epic>/<ID>  a closed map ticket\n" +
			"  spec <path>#<heading>       a heading of that file, in this worktree or in the\n" +
			"                              ticket store project\n\n" +
			"gx checks that a written decision exists, not what it means. It also refuses a\n" +
			"state with a part that a later ticket or epic builds, a state changed during the\n" +
			"run, and a new picture that drops a part with no Person's yes to a question\n" +
			"with `unit: <state> | <part>`. A refusal or a failed capture leaves the mock\n" +
			"untouched.\n\n" + mockBuildLogHelp,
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
			deps := mockrun.Logged(env, dataDir, c.OutOrStdout())
			if d.StartFixture != nil {
				deps.Start = d.StartFixture
			}
			if d.PrepareWeb != nil {
				deps.Prepare = d.PrepareWeb
			}
			if d.CompareMock != nil {
				deps.Compare = d.CompareMock
			}
			// As `mock check`: cancel on an interrupt, to stop the child groups.
			ctx, stop := signal.NotifyContext(c.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			err = mockrun.Repair(ctx, mockrun.RepairOptions{
				Options: mockrun.Options{
					TicketPath: path, ProjectDir: filepath.Dir(filepath.Dir(filepath.Dir(path))),
					Browser: mockcapture.Browser{Run: d.MockBrowser, Env: env, Dir: root}, Out: c.OutOrStdout(),
				},
				Mock: mock, State: state, Proofs: proofs,
				FindTicket: func(addr string) (tickets.Ticket, bool, error) {
					_, at, err := ticketref.Locate(d.dirs(), cwd, addr)
					if err != nil {
						return tickets.Ticket{}, false, err
					}
					return at.Ticket, tickets.IsMapEpic(at.Epic.Path), nil
				},
			}, deps)
			if err != nil {
				return err
			}
			return PingAndPrintTicketRef(d.Env, path, false, c.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&mock, "mock", "", "the mock file, as the ticket's ## Mock check lists it")
	cmd.Flags().StringVar(&state, "state", "", "the mock state")
	cmd.Flags().StringArrayVar(&proofs, "proof", nil, "the proof of one difference: give one for each")
	_ = cmd.MarkFlagRequired("mock")
	_ = cmd.MarkFlagRequired("state")
	return cmd
}
