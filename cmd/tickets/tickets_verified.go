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
	var units string
	cmd := &cobra.Command{
		Use:   "add <addr|path>",
		Short: "write one unit's ## Results line and ## Verified entry",
		Long: "Writes one unit's line in ## Results and its entry in ## Verified, at the HEAD of the\n" +
			"current worktree. A second call for the unit replaces both. History entries and findings\n" +
			"are not changed.\n\n" +
			"--units records the same verdict and note for many Story units in one write, for example\n" +
			"--units 1-10,13. Mock states units stay single-form only (use gx tickets mock add).",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			results, lines, err := verifiedAddResults(r, units)
			if err != nil {
				return err
			}
			path, err := ticketref.ResolveWriteRef(d.dirs(), d.Getwd, args[0])
			if err != nil {
				return err
			}
			return runTicketsVerifiedAdd(d, path, results, lines, c.OutOrStdout())
		},
	}
	for _, f := range []struct {
		name  string
		value *string
		usage string
	}{
		{"unit", &r.Unit, `the unit key as written in ## Stories: "Story <n>" (a "Mock states: <name>" unit is refused: use gx tickets mock add). Required unless --units is given`},
		{"verdict", &r.Verdict, "pass, fail or unchecked"},
		{"note", &r.Note, "the covering check, the failure or the reason"},
	} {
		cmd.Flags().StringVar(f.value, f.name, "", f.usage)
		if f.name != "unit" {
			_ = cmd.MarkFlagRequired(f.name)
		}
	}
	cmd.Flags().StringVar(&units, "units", "",
		`Story numbers and ascending ranges, for example "1-10,13": each n records "Story <n>" with the same verdict and note (Story units only; refused with --unit or --mock-label)`)
	cmd.Flags().StringVar(&r.MockLabel, "mock-label", "",
		`refused: a Mock states unit is recorded part by part with "gx tickets mock add"`)
	return cmd
}

// verifiedAddResults turns the flags into the results to record and the output
// line for each: the single form gives one result, --units one per number.
func verifiedAddResults(r schema.StoryResult, units string) ([]schema.StoryResult, []string, error) {
	if units == "" {
		if r.Unit == "" {
			return nil, nil, fmt.Errorf("one of --unit or --units is required")
		}
		return []schema.StoryResult{r}, nil, nil
	}
	if r.Unit != "" || r.MockLabel != "" {
		return nil, nil, fmt.Errorf("--units cannot be combined with --unit or --mock-label")
	}
	items, err := schema.ParseStoryUnits(units)
	if err != nil {
		return nil, nil, err
	}
	var results []schema.StoryResult
	var lines []string
	for _, it := range items {
		for n := it.From; n <= it.To; n++ {
			sr := r
			sr.Unit = fmt.Sprintf("Story %d", n)
			results = append(results, sr)
		}
		lines = append(lines, fmt.Sprintf("Story %s: %s", it.Text, r.Verdict))
	}
	return results, lines, nil
}

// runTicketsVerifiedAdd records every result in path's ticket under the
// per-ticket lock, so both sections change in one write, and prints one line per
// entry of lines (none for the single form) and then the ticket's address. A
// refused result fails the call with no write.
func runTicketsVerifiedAdd(d Deps, path string, results []schema.StoryResult, lines []string, w io.Writer) error {
	wd, err := d.Getwd()
	if err != nil {
		return err
	}
	commit, err := git.RevParse(wd, "HEAD")
	if err != nil {
		return fmt.Errorf("reading HEAD of the current worktree: %w", err)
	}
	var rerr error
	err = schema.UpdateTicketWithBody(path, func(_ *schema.Ticket, body *string) {
		next := *body
		for _, r := range results {
			r.Commit = commit
			if next, rerr = schema.RecordResult(next, r); rerr != nil {
				return
			}
		}
		*body = next
	})
	if err == nil {
		err = rerr
	}
	if err != nil {
		return err
	}
	for _, l := range lines {
		fmt.Fprintln(w, l)
	}
	return PingAndPrintTicketRef(d.Env, path, false, w)
}
