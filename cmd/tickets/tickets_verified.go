package tickets

import (
	"fmt"
	"io"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/tickets/schema"

	"github.com/spf13/cobra"
)

func newTicketsVerifiedCmd(d Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "verified",
		Short: "record a verify ticket's story results",
	}
	cmd.AddCommand(newTicketsVerifiedAddCmd(d))
	return cmd
}

func newTicketsVerifiedAddCmd(d Deps) *cobra.Command {
	var r schema.StoryResult
	cmd := &cobra.Command{
		Use:   "add <addr|path>",
		Short: "write one unit's ## Results line and ## Verified entry",
		Long: "Writes one unit's line in ## Results and its entry in ## Verified, at the HEAD of the\n" +
			"current worktree. A second call for the unit replaces both. History entries and findings\n" +
			"are not changed.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			path, err := ticketref.ResolveWriteRef(d.dirs(), d.Getwd, args[0])
			if err != nil {
				return err
			}
			return runTicketsVerifiedAdd(d, path, r, c.OutOrStdout())
		},
	}
	for _, f := range []struct {
		name  string
		value *string
		usage string
	}{
		{"unit", &r.Unit, `the unit key as written in ## Stories: "Story <n>" (a "Mock states: <name>" unit is refused: use gx tickets mock add)`},
		{"verdict", &r.Verdict, "pass, fail or unchecked"},
		{"note", &r.Note, "the covering check, the failure or the reason"},
	} {
		cmd.Flags().StringVar(f.value, f.name, "", f.usage)
		_ = cmd.MarkFlagRequired(f.name)
	}
	cmd.Flags().StringVar(&r.MockLabel, "mock-label", "",
		`refused: a Mock states unit is recorded part by part with "gx tickets mock add"`)
	return cmd
}

// runTicketsVerifiedAdd records r in path's ticket under the per-ticket lock, so
// both sections change in one write, and prints the ticket's address.
func runTicketsVerifiedAdd(d Deps, path string, r schema.StoryResult, w io.Writer) error {
	wd, err := d.Getwd()
	if err != nil {
		return err
	}
	if r.Commit, err = git.RevParse(wd, "HEAD"); err != nil {
		return fmt.Errorf("reading HEAD of the current worktree: %w", err)
	}
	var rerr error
	err = schema.UpdateTicketWithBody(path, func(_ *schema.Ticket, body *string) {
		*body, rerr = schema.RecordResult(*body, r)
	})
	if err == nil {
		err = rerr
	}
	if err != nil {
		return err
	}
	return PingAndPrintTicketRef(d.Env, path, false, w)
}
