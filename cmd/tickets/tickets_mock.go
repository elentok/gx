package tickets

import (
	"path/filepath"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/tickets/mockresults"

	"github.com/spf13/cobra"
)

func newTicketsMockCmd(d Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mock",
		Short: "record a ticket's mock check results",
	}
	cmd.AddCommand(newTicketsMockAddCmd(d), newTicketsMockHandOverCmd(d), newTicketsMockCheckCmd(d), newTicketsMockClicksCmd(d), newTicketsMockRepairCmd(d), newTicketsMockGroupsCmd(d), newTicketsMockReviewCmd(d), newTicketsMockPictureCmd(d), newTicketsMockAnswerCmd(d), newTicketsMockMarkCmd(d), newTicketsMockFinishCmd(d))
	return cmd
}

func newTicketsMockAddCmd(d Deps) *cobra.Command {
	var o mockresults.AddOptions
	cmd := &cobra.Command{
		Use:   "add <addr|path>",
		Short: "record one mock state, width and part result in ## Mock results",
		Long: "Records one result for one unit (mock file, state, width, part) of the ticket's\n" +
			"## Mock check. A second call for the unit replaces the first. A web mock takes only\n" +
			"unchecked here: `gx tickets mock check` records its pass or fail. --terminal marks a\n" +
			"terminal mock, and the result binds to the whole tree. A terminal pass needs --png\n" +
			"twice (the mock shot, then the built shot); a fail needs --note with one\n" +
			"`<part> <property>` line per difference; an unchecked needs --note with the reason.\n" +
			"--unshowable marks a terminal unchecked whose part the mock lacks or shows broken:\n" +
			"it does not block finished.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			path, err := ticketref.ResolveWriteRef(d.dirs(), d.Getwd, args[0])
			if err != nil {
				return err
			}
			if o.WorktreeDir, err = d.Getwd(); err != nil {
				return err
			}
			o.TicketPath, o.Approved = path, mockapprovals.Approver(path)
			o.ProjectDir = filepath.Dir(filepath.Dir(filepath.Dir(path)))
			if err := mockresults.Add(o); err != nil {
				return err
			}
			return PingAndPrintTicketRef(d.Env, path, false, c.OutOrStdout())
		},
	}
	for _, f := range []struct {
		name  string
		value *string
		usage string
	}{
		{"mock", &o.Mock, "the mock file, as the ticket's ## Mock check lists it"},
		{"state", &o.State, "the mock state"},
		{"width", &o.Width, "the width, such as 390 or 390px"},
		{"part", &o.Part, "the data-mock-part name"},
		{"verdict", &o.Verdict, "pass, fail or unchecked"},
	} {
		cmd.Flags().StringVar(f.value, f.name, "", f.usage)
		_ = cmd.MarkFlagRequired(f.name)
	}
	cmd.Flags().StringVar(&o.Note, "note", "", "a fail's differences (one `<part> <property>` per line) or an unchecked's reason")
	cmd.Flags().StringArrayVar(&o.PNGs, "png", nil, "a pass's PNG: give it twice, the mock shot then the built shot")
	cmd.Flags().BoolVar(&o.Terminal, "terminal", false, "a terminal mock: skip the web build check, bind to the whole tree")
	cmd.Flags().BoolVar(&o.Unshowable, "unshowable", false, "with --terminal and unchecked: the mock lacks the part or shows it broken")
	return cmd
}
