package ticketsflow

import (
	"fmt"
	"io"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/cmd/ticketsflow/runlogview"

	"github.com/spf13/cobra"
)

// Commands returns the flow-side verbs of `gx tickets`: epic, follow-up, the
// ensure verbs, verify-plan, verify-parts, calibration, lint-claims and filter-run-log.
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
		newTicketsLintClaimsCmd(d),
		newTicketsVerifyPlanCmd(d),
		newTicketsVerifyPartsCmd(d),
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
	var followUpForce, followUpUrgent bool
	var followUpReason string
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
			return runTicketsFollowUpAdd(d, epicPath, body, followUpCategory, followUpAddOptions{Force: followUpForce, JSON: followUpJSON, Urgent: followUpUrgent, Reason: followUpReason}, c.OutOrStdout())
		},
	}
	followUpAddCmd.Flags().StringVar(&followUpBody, "body", "-", "follow-up body, or - to read it from stdin")
	followUpAddCmd.Flags().StringVar(&followUpCategory, "category", "", "bug or idea (alternative to category: in the body frontmatter)")
	followUpAddCmd.Flags().BoolVar(&followUpForce, "force", false, "file it even when an open follow-up has the same title")
	followUpAddCmd.Flags().BoolVar(&followUpJSON, "json", false, "emit {address, path} JSON")
	followUpAddCmd.Flags().BoolVar(&followUpUrgent, "urgent", false, "file it urgent (needs --reason)")
	followUpAddCmd.Flags().StringVar(&followUpReason, "reason", "", "one line on why it is urgent, with --urgent")
	followUpCmd.AddCommand(followUpAddCmd)
	followUpCmd.AddCommand(newTicketsFollowUpUrgentCmds(d)...)
	var followUpProject string
	var followUpSearchAll bool
	var followUpQueries []string
	var followUpQueriesFile, followUpOut string
	followUpSearchCmd := &cobra.Command{
		Use:   "search <words...>",
		Short: "rank open, test-health and archived follow-ups by relevance to the words",
		Long: "Find open and archived follow-ups, and the project's test-health tickets, that share a word with the query, and rank them\n" +
			"by relevance (BM25 over the title and the whole body, so a rare word counts more than a common one). A word is a run of\n" +
			"letters and digits, matched whole and ignoring case. A word that repeats in a query counts each time. Equal scores rank\n" +
			"newest first. Prints address, status and title per hit; an archived or closed test-health hit also shows its close reason.\n" +
			"The groups print in this order: open, test-health (every status), archived. Each group holds at most 10 hits per query.\n" +
			"In test-health, a hit on a test's name (TestFoo, foo.test.ts, foo.e2e.ts), also inside a longer word, comes first, and\n" +
			"equal scores put unfinished tickets first. A line counts the hits left out of each group (--all prints them). No hit\n" +
			"prints \"no matches\".\n\n" +
			"With --queries-file and --out, write the 10 best hits of each query, across all groups, to the --out file, each with the\n" +
			"first line of its ## Problem. In the queries file, a \"=== <id>\" line starts a query and the lines under it are its text.\n" +
			"The id is one word with no spaces; any other line, such as \"=== RUN   TestX\", is query text.\n" +
			"This form takes no words, --query or --all.",
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			switch {
			case followUpQueriesFile == "" && followUpOut == "":
				return runTicketsFollowUpSearch(d, followUpProject, args, followUpQueries, followUpSearchAll, c.OutOrStdout())
			case followUpQueriesFile == "":
				return fmt.Errorf("--out needs --queries-file")
			case followUpOut == "":
				return fmt.Errorf("--queries-file needs --out")
			case len(args) > 0 || len(followUpQueries) > 0 || followUpSearchAll:
				return fmt.Errorf("--queries-file takes no words, --query or --all")
			}
			return runTicketsFollowUpCandidates(d, followUpProject, followUpQueriesFile, followUpOut, c.OutOrStdout())
		},
	}
	followUpSearchCmd.Flags().StringVar(&followUpQueriesFile, "queries-file", "", "file of \"=== <id>\" queries (the id is one word, no spaces); write each one's best hits to --out")
	followUpSearchCmd.Flags().StringVar(&followUpOut, "out", "", "file that --queries-file writes to")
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
