package tickets

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/server/mockreview"
	gxtickets "github.com/elentok/gx/tickets"

	"github.com/spf13/cobra"
)

func newTicketsMockGroupsCmd(d Deps) *cobra.Command {
	var input string
	cmd := &cobra.Command{
		Use:   "groups <addr|path> [--groups <file|->]",
		Short: "record the groups of the epic's mock review",
		Long: "Takes the mock review ticket. --groups is a JSON array, each entry one group:\n\n" +
			`  {"title": "", "reason": "", "recommendation": "fix" or "keep",` + "\n" +
			`   "screens": [{"screen": {"file": "", "state": "", "width": ""},` + "\n" +
			`     "differences": ["<id>"]}]}` + "\n\n" +
			"gx tickets mock review <project:epic> --open prints the id of each open difference.\n" +
			"The groups replace those of the current round. Each open difference they leave\n" +
			"out goes to a group for its screen. A group with no title, another\n" +
			"recommendation, no screens, a screen with no differences or a difference that\n" +
			"is not open is refused. gx adds the screens that did not open or have a part\n" +
			"the mock cannot show. A screen that did not open keeps the differences the\n" +
			"round already has of it. Without --groups there are no given groups.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			path, err := ticketref.ResolveWriteRef(d.dirs(), d.Getwd, args[0])
			if err != nil {
				return err
			}
			var groups []mockreview.GivenGroup
			if input != "" {
				if groups, err = readGroups(d, input); err != nil {
					return fmt.Errorf("--groups: %w", err)
				}
			}
			epic := gxtickets.LoadEpicAt(filepath.Dir(filepath.Dir(path)))
			if err := mockreview.Regroup(epic, groups); err != nil {
				return err
			}
			return PingAndPrintTicketRef(d.Env, path, false, c.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&input, "groups", "", "the groups as JSON: a file, or - for stdin")
	return cmd
}

func readGroups(d Deps, input string) ([]mockreview.GivenGroup, error) {
	raw, err := readResolveInput(d.Stdin, input)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	// A misspelled field would otherwise drop what it holds.
	dec.DisallowUnknownFields()
	var groups []mockreview.GivenGroup
	err = dec.Decode(&groups)
	return groups, err
}
