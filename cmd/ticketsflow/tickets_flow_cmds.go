package ticketsflow

import (
	"io"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/cmd/ticketsflow/runlogview"

	"github.com/spf13/cobra"
)

// Commands returns the flow-side verbs of `gx tickets`: epic,
// publish, follow-up, the ensure verbs, verify-plan, calibration, lint-claims
// and filter-run-log.
func Commands(d Deps) []*cobra.Command {
	return []*cobra.Command{
		newTicketsCalibrationCmd(d),
		ticketref.NewEpicScopedCmd(d.Env, "ensure-code-review <epic>",
			"no-op if the epic has a code-review ticket, else stamp out a stub",
			func(epicPath string, _ []string, out io.Writer) error {
				return runTicketsEnsureCodeReview(epicPath, out)
			}),
		ticketref.NewEpicScopedCmd(d.Env, "ensure-verify <epic>",
			"no-op if the epic has a verify ticket, else stamp out a stub",
			func(epicPath string, _ []string, out io.Writer) error {
				return runTicketsEnsureVerify(epicPath, out)
			}),
		newTicketsPublishCmd(d),
		newTicketsLintClaimsCmd(d),
		newTicketsVerifyPlanCmd(d),
		newTicketsFollowUpCmd(d),
		newTicketsEpicCmd(d),
		newTicketsFilterRunLogCmd(d),
		newTicketsPausedCmd(d),
		newTicketsStartDesignCmd(d),
	}
}

func newTicketsFollowUpCmd(d Deps) *cobra.Command {
	followUpCmd := &cobra.Command{
		Use:   "follow-up",
		Short: "work with follow-ups, the contributor outbox",
	}
	var followUpBody string
	var followUpJSON bool
	var followUpCategory string
	var followUpForce bool
	followUpAddCmd := &cobra.Command{
		Use:   "add <project:epic>",
		Short: "file one follow-up (draft, research) into a follow-ups epic, enforcing the follow-up format",
		Long: "File one follow-up (draft, research) into a follow-ups epic, enforcing the follow-up format.\n\n" +
			"The body needs a category (bug or idea) and these non-empty ## sections:\n" +
			"  Source, Problem, Suggested fix\n" +
			"  Evidence (bug only)",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			epicPath, _, err := ticketref.ResolveAddTarget(d.Env, args[0], "")
			if err != nil {
				return err
			}
			body, err := cmdbase.ReadBodyArg(d.Stdin, followUpBody)
			if err != nil {
				return err
			}
			return runTicketsFollowUpAdd(d, epicPath, body, followUpCategory, followUpAddOptions{Force: followUpForce, JSON: followUpJSON}, c.OutOrStdout())
		},
	}
	followUpAddCmd.Flags().StringVar(&followUpBody, "body", "-", "follow-up body, or - to read it from stdin")
	followUpAddCmd.Flags().StringVar(&followUpCategory, "category", "", "bug or idea (alternative to category: in the body frontmatter)")
	followUpAddCmd.Flags().BoolVar(&followUpForce, "force", false, "file it even when an open follow-up has the same title")
	followUpAddCmd.Flags().BoolVar(&followUpJSON, "json", false, "emit {address, path} JSON")
	followUpCmd.AddCommand(followUpAddCmd)
	var followUpProject string
	var followUpSearchAll bool
	var followUpQueries []string
	followUpSearchCmd := &cobra.Command{
		Use:   "search <words...>",
		Short: "find open, test-health and archived follow-ups whose title or Problem mentions any of the words (a quoted phrase counts as separate words)",
		Long: "Find open and archived follow-ups, and the project's test-health tickets, whose title or ## Problem mentions any of the words\n" +
			"(case-insensitive, OR). A quoted phrase counts as separate words. Prints address, status and title per hit; an archived or\n" +
			"closed test-health hit also shows its close reason. Open hits rank by the number of distinct query words they match, then newest first,\n" +
			"at most 10 per query. test-health hits (every status) print next, after the open hits: a word that names a test (TestFoo, foo.test.ts,\n" +
			"foo.e2e.ts) also matches anywhere in the ticket body; they rank test-name match, matched words, unfinished, newest, at most\n" +
			"10 per query. Archived hits print newest first, at most 10. A line counts the hits left out of each group (--all prints them).\n" +
			"No hit prints \"no matches\".",
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			return runTicketsFollowUpSearch(d, followUpProject, args, followUpQueries, followUpSearchAll, c.OutOrStdout())
		},
	}
	followUpSearchCmd.Flags().StringArrayVar(&followUpQueries, "query", nil, "an extra query (repeatable); each query with no hit prints \"no matches: <query>\"")
	followUpSearchCmd.Flags().BoolVar(&followUpSearchAll, "all", false, "print every open, test-health and archived hit, not just 10")
	followUpSearchCmd.Flags().StringVar(&followUpProject, "project", "", "project to search (default: the cwd's)")
	followUpCmd.AddCommand(followUpSearchCmd)
	return followUpCmd
}

func newTicketsFilterRunLogCmd(d Deps) *cobra.Command {
	var filter runlogview.Filter
	cmd := ticketref.NewEpicScopedCmd(d.Env, "filter-run-log <epic>",
		"print an epic's run-log.jsonl events, filtered by ticket/event type",
		func(epicPath string, _ []string, out io.Writer) error {
			return runlogview.Print(epicPath, filter, out)
		})
	cmd.Flags().BoolVar(&filter.Scans, "scans", false, "include scheduler-scan events (hidden by default)")
	cmd.Flags().StringVar(&filter.Ticket, "ticket", "", "only events for this ticket id")
	cmd.Flags().StringArrayVar(&filter.Events, "event", nil, "only events of this type (repeatable)")
	cmd.Flags().StringArrayVar(&filter.ExcludeEvents, "exclude-event", nil, "hide events of this type (repeatable)")
	cmd.Flags().IntVar(&filter.Tail, "tail", 0, "only the last N matching events (0 = all)")
	return cmd
}
