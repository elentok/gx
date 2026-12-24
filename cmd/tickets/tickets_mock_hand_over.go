package tickets

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockhandover"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockresults"

	"github.com/spf13/cobra"
)

func newTicketsMockHandOverCmd(d Deps) *cobra.Command {
	var mock, state string
	cmd := &cobra.Command{
		Use:   "hand-over <from> <to> --mock <file> --state <s>",
		Short: "move an unreachable mock state to a later open implement ticket",
		Long: "Moves the whole state (widths, parts, fresh results and approvals) from <from>'s\n" +
			"## Mock check into <to>'s, and marks it \"handed to <to>\" in <from>'s ## Mock results,\n" +
			"where it counts as settled. <to> must be an open implement ticket of the same epic,\n" +
			"blocked by <from>, and list at most 4 states. A refusal writes nothing.",
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			path, err := runMockHandOver(d, args[0], args[1], mock, state)
			if err != nil {
				return err
			}
			return PingAndPrintTicketRef(d.Env, path, false, c.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&mock, "mock", "", "the mock file, as the ticket's ## Mock check lists it")
	cmd.Flags().StringVar(&state, "state", "", "the mock state")
	_ = cmd.MarkFlagRequired("mock")
	_ = cmd.MarkFlagRequired("state")
	return cmd
}

// runMockHandOver checks the rules, then moves the state. It returns the path of
// the target ticket.
func runMockHandOver(d Deps, fromArg, toArg, mock, state string) (string, error) {
	cwd, err := d.Getwd()
	if err != nil {
		return "", err
	}
	from, err := locateForHandOver(d, cwd, fromArg)
	if err != nil {
		return "", err
	}
	to, err := locateForHandOver(d, cwd, toArg)
	if err != nil {
		return "", err
	}
	file := mockresults.Resolve(from.projectDir, mock)
	key := file + "|" + state
	if !slices.ContainsFunc(mockmisses.Units(from.projectDir, from.body), func(u mockmisses.Unit) bool { return u.File == file && u.State == state }) {
		return "", fmt.Errorf("%s does not list state %q of mock %s", from.addr, state, file)
	}
	read := ticketref.LogReader(d.dirs(), cwd)
	unsettled, err := mockapprovals.UnsettledKeys(from.projectDir, cwd, from.addr.String(), from.path, read)
	if err != nil {
		return "", err
	}
	toKeys := map[string]bool{}
	for _, u := range mockmisses.Units(to.projectDir, to.body) {
		toKeys[u.File+"|"+u.State] = true
	}
	edges := map[string][]string{}
	for _, t := range to.epic.Tickets {
		edges[t.Identifier] = t.BlockedBy
	}
	if err := mockhandover.Check(mockhandover.Input{
		From: from.addr.ID, To: to.addr.ID,
		FromType: from.ticket.Type, ToType: to.ticket.Type, ToStatus: to.ticket.Status,
		FromEpic: from.addr.Project + ":" + from.addr.Epic, ToEpic: to.addr.Project + ":" + to.addr.Epic,
		BlockedBy: edges, ToStates: len(toKeys),
		SettledInFrom: !slices.Contains(unsettled, key), ListedInTo: toKeys[key],
	}); err != nil {
		return "", fmt.Errorf("hand-over refused: %w", err)
	}
	err = mockapprovals.HandOver(from.projectDir, cwd, from.addr.String(), from.path, to.addr.String(), to.path, file, state, read)
	return to.path, err
}

// handOverEnd is one ticket of a hand-over, read once.
type handOverEnd struct {
	addr       tickets.Address
	ticket     tickets.Ticket
	epic       tickets.Epic
	path, body string
	projectDir string
}

func locateForHandOver(d Deps, cwd, arg string) (handOverEnd, error) {
	a, at, err := ticketref.Locate(d.dirs(), cwd, arg)
	if err != nil {
		return handOverEnd{}, err
	}
	if refusal := at.FollowedRefusal(a); refusal != nil {
		return handOverEnd{}, refusal
	}
	raw, err := os.ReadFile(at.Ticket.Path)
	if err != nil {
		return handOverEnd{}, err
	}
	return handOverEnd{at.Addr, at.Ticket, at.Epic, at.Ticket.Path, string(raw),
		filepath.Dir(filepath.Dir(filepath.Dir(at.Ticket.Path)))}, nil
}
