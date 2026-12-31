package tickets

import (
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockrun"

	"github.com/spf13/cobra"
)

func newTicketsMockClicksCmd(d Deps) *cobra.Command {
	var o mockrun.ClicksOptions
	cmd := &cobra.Command{
		Use:   "clicks <addr|path>",
		Short: "replace the build click list of one mock state",
		Long: "Replaces the clicks that `gx tickets mock check` runs to open one state of the\n" +
			"ticket, for example after a button was renamed, without saving the mock\n" +
			"again. Only that state's results become stale.\n\n" + mockStatesHelp + "\n\n" +
			"--clicks takes the list form of a state list's build_clicks: a JSON list of\n" +
			"selectors, such as '[\"button.menu\", \"[title=More]\"]', or '[]' for no clicks.\n" +
			"\"press:<key>\" presses a key (\"press:Meta+e\"), \"type:<text>\" types into the focus,\n" +
			"\"hold:<text>\" never answers URLs with the text and \"fail:<text>\" fails them.\n" +
			"\"answer:<text> <json>\" answers them with that JSON and status 200; they never\n" +
			"reach the server.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			path, err := ticketref.ResolveWriteRef(d.dirs(), d.Getwd, args[0])
			if err != nil {
				return err
			}
			o.TicketPath, o.ProjectDir = path, tickets.ProjectDirOf(path)
			if err := mockrun.SetClicks(o); err != nil {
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
		{"clicks", &o.Clicks, "the new build click list, a JSON list of entries"},
	} {
		cmd.Flags().StringVar(f.value, f.name, "", f.usage)
		_ = cmd.MarkFlagRequired(f.name)
	}
	cmd.Flags().StringVar(&o.Scenario, "scenario", "", "a new fixture scenario for the state; without it the stored one stays")
	return cmd
}
