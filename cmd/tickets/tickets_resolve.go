package tickets

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/tickets/mapresolve"
)

func newTicketsResolveCmd(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "resolve <addr> <file|->",
		Short: "close a map ticket in one go: write its Resolution, append its map line, set it done",
		Long: "The input is markdown with ## Resolution plus exactly one of:\n\n" +
			"  ## Decisions\n  - <one-line gist>\n\n" +
			"  ## Out of scope\n  - <why it is out of scope, or \"forked to <kind> <name>\">\n\n" +
			"Each \"- \" item under Decisions becomes one line in the map's \"Decisions so far\",\n" +
			"in order. The one Out of scope line goes to the map's \"Out of scope\" (created\n" +
			"after \"Not yet specified\" when missing). Lines read \"- [<ticket title>](<addr>): <gist>\".\n" +
			"An \"Amends:\" line is left out of the map. Wrapped lines of an item must be indented.\n" +
			"The ticket is set done and commitless; claimed_at is stamped when missing.\n" +
			"Its \"## Waiting for the Person\" section, if any, is removed.\n" +
			"Only an open or claimed ticket of a kind: map epic is resolved. To change a\n" +
			"done ticket's decision, follow the Amend operation instead.",
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			path, err := ticketref.ResolveWriteRef(d.dirs(), d.Getwd, args[0])
			if err != nil {
				return err
			}
			return runTicketsResolve(d, path, args[1], c.OutOrStdout())
		},
	}
}

// readResolveInput reads the input file, or stdin for "-".
func readResolveInput(stdin io.Reader, arg string) (string, error) {
	if arg == "-" {
		return cmdbase.ReadBodyArg(stdin, arg)
	}
	b, err := os.ReadFile(arg)
	return string(b), err
}

func runTicketsResolve(d Deps, path, inputArg string, w io.Writer) error {
	if ticketref.IsEpicTicketMD(path) {
		return errors.New("resolve takes a map ticket address (project:epic/NN), not an epic")
	}
	label := ticketref.TicketLabel(path)
	raw, err := readResolveInput(d.Stdin, inputArg)
	if err != nil {
		return err
	}
	in, err := mapresolve.Parse(raw)
	if err != nil {
		return err
	}
	totals, err := mapTicketTotals(d.dirs(), path)
	if err != nil {
		return err
	}
	res, err := mapresolve.Resolve(mapresolve.Ticket{Path: path, Label: label, Totals: totals}, in)
	if err != nil {
		return err
	}
	mapLabel := ticketref.TicketLabel(res.MapPath)
	ticketref.PingLabels(d.Dial(), label, mapLabel)
	fmt.Fprintf(w, "%s: resolved (Resolution written, status=done, commitless=true)\n", label)
	fmt.Fprintf(w, "%s: %d line(s) appended to %s\n", mapLabel, res.Lines, res.Section)
	if res.Left > 0 {
		fmt.Fprintf(w, "Open or claimed map tickets left: %d. End the run: gx claims the next ticket in a fresh run.\n", res.Left)
	} else {
		fmt.Fprintln(w, "No open or claimed map tickets left. End the run: the next run detects the next step.")
	}
	return nil
}
