package tickets

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/forkprogress"
	"github.com/elentok/gx/tickets/mockhandover"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/schema"

	"github.com/spf13/cobra"
)

func newTicketsMockHandOverCmd(d Deps) *cobra.Command {
	var mock, state, note string
	cmd := &cobra.Command{
		Use:   "hand-over <from> (<to> --mock <file> --state <s> | mock-review --note <text>)",
		Short: "move unchecked mock states to a later ticket or to the mock review",
		Long: "Two forms. A refusal writes nothing.\n\n" +
			"hand-over <from> <to> --mock <file> --state <s>\n" +
			"Moves the whole state (widths, parts, fresh results and approvals) from <from>'s\n" +
			"## Mock check into <to>'s, and marks it \"handed to <to>\" in <from>'s ## Mock results,\n" +
			"where it counts as settled. <to> must be an open implement ticket of the same epic,\n" +
			"blocked by <from>, and list at most 4 states.\n\n" +
			"hand-over <from> mock-review --note <text>\n" +
			"Leaves every unsettled state of <from> to the mock review, where each counts as\n" +
			"settled. Only for the second follow-on in a row with no checked state: ## Fork progress\n" +
			"counts a no-progress link and no inherited state is settled. The note says what blocks\n" +
			"the screen and how to reach it: the fixture scenario, the clicks, and what the fixture\n" +
			"or the build lacks.",
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			flags := c.Flags()
			var path string
			var err error
			switch {
			case args[1] == mockresults.ReviewTarget:
				if flags.Changed("mock") || flags.Changed("state") {
					return fmt.Errorf("the %s form takes no --mock and no --state: it hands every unsettled state over", args[1])
				}
				path, err = runMockHandToReview(d, args[0], note)
			case flags.Changed("note"):
				return fmt.Errorf("--note goes only with the %s form", mockresults.ReviewTarget)
			case mock == "" || state == "":
				return fmt.Errorf("the hand-over to a ticket needs --mock and --state")
			default:
				path, err = runMockHandOver(d, args[0], args[1], mock, state)
			}
			if err != nil {
				return err
			}
			return PingAndPrintTicketRef(d.Env, path, false, c.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&mock, "mock", "", "the mock file, as the ticket's ## Mock check lists it")
	cmd.Flags().StringVar(&state, "state", "", "the mock state")
	cmd.Flags().StringVar(&note, "note", "", "mock-review form: what blocks the screen and how to reach it")
	return cmd
}

// runMockHandToReview checks the rules, then leaves every unsettled state of the
// ticket to the mock review. It returns the ticket's path.
func runMockHandToReview(d Deps, fromArg, note string) (string, error) {
	if strings.TrimSpace(note) == "" {
		return "", errors.New("--note is required: say what blocks the screen and how to reach it")
	}
	if slices.ContainsFunc(strings.Split(note, "\n"), func(l string) bool { return strings.HasPrefix(l, "## ") }) {
		return "", errors.New("--note must hold no line that starts with `## `")
	}
	cwd, err := d.Getwd()
	if err != nil {
		return "", err
	}
	from, err := locateForHandOver(d, cwd, fromArg)
	if err != nil {
		return "", err
	}
	if from.ticket.Type == string(schema.TypeVerify) {
		return "", fmt.Errorf("hand-over refused: %s is a verify ticket", from.addr)
	}
	unsettled, err := mockapprovals.UnsettledKeys(from.projectDir, cwd, from.addr.String(), from.path, ticketref.LogReader(d.dirs(), cwd))
	if err != nil {
		return "", err
	}
	if len(unsettled) == 0 {
		return "", fmt.Errorf("hand-over refused: %s has nothing left to hand over", from.addr)
	}
	if !forkprogress.Parse(from.body).MayHandToReview(unsettled) {
		return "", fmt.Errorf("hand-over refused: only the second follow-on in a row with no checked state may use the %s form. "+
			"Check the state (`gx tickets mock check %s`) or fork a child ticket", mockresults.ReviewTarget, from.addr)
	}
	return from.path, mockapprovals.HandToReview(from.path, unsettled, note, time.Now())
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
