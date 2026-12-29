// Package tickets builds `gx tickets`: the core verbs that read and edit
// tickets directly, plus the extra commands root hands in.
package tickets

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"slices"
	"time"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/cmd/ticketsmove"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/selfbuild"
	"github.com/elentok/gx/tickets/ticketspec"
	"github.com/elentok/gx/ui/nav"

	"github.com/spf13/cobra"
)

// Deps is the hooks of `gx tickets` on top of the shared env.
type Deps struct {
	cmdbase.Env
	// OpenTab opens the full-screen UI at a tab (bare `gx tickets`).
	OpenTab func(nav.TabID) error
	// ReadSessionHarness reads a gx session's harness name from the server.
	ReadSessionHarness func(sessionID string) (string, error)
	// Now is the clock of `summary add`; nil means time.Now.
	Now func() time.Time
	// CommandTree builds the gx command tree `add --body` checks quoted commands
	// against, lazily: building it at construction would recurse. Nil skips the
	// claim lint.
	CommandTree func() *cobra.Command
	// Delegation lets that check ask a gx checkout's own build; nil never does.
	Delegation *selfbuild.Delegation
	// MockBrowser, StartFixture, PrepareWeb and CompareMock are the slow parts of
	// `mock repair`; nil means the real ones.
	MockBrowser  mockcapture.Runner
	StartFixture mockcapture.FixtureStarter
	PrepareWeb   func(ctx context.Context, root string) error
	CompareMock  func(context.Context, mockcapture.Browser, mockcapture.CompareRequest) (mockcapture.Compared, error)
}

func (d Deps) dirs() config.Dirs { return d.Env.Dirs() }

// New builds `gx tickets` with the core verbs and adds extra as further
// subcommands (root passes the verbs that have not moved here yet).
func New(d Deps, extra ...*cobra.Command) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "tickets",
		Aliases: []string{"tk"},
		Short:   "open the tickets UI",
		Args:    cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			return d.OpenTab(nav.TabTickets)
		},
	}
	cmd.AddCommand(
		newTicketsSetCmd(d),
		newTicketsSchemaCmd(),
		newTicketsAddCmd(d),
		newTicketsSectionCmd(d),
		newTicketsResolveCmd(d),
		newTicketsSummaryCmd(d),
		newTicketsVerifiedCmd(d),
		newTicketsMockCmd(d),
		ticketsmove.NewMoveCmd(d.Env),
		ticketsmove.NewCloseCmd(d.Env),
		newTicketsShowCmd(d),
		newTicketsLogCmd(d),
		newTicketsRootCmd(d),
		newTicketsEpicsCmd(d),
	)
	cmd.AddCommand(extra...)
	return cmd
}

func newTicketsSchemaCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "schema",
		Short: "print the ticket frontmatter schema (settable and read-only fields)",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			_, err := fmt.Fprint(c.OutOrStdout(), ticketsSchemaText)
			return err
		},
	}
}

func newTicketsAddCmd(d Deps) *cobra.Command {
	var addParent, addSlug, addBody string
	var addJSON bool
	var addCmd *cobra.Command
	addCmd = ticketref.NewEpicScopedCmd(d.Env, "add <epic|parent-addr>",
		"atomically allocate the next ticket ID and stamp out a ticket (a draft stub, or open with --body)",
		func(arg string, _ []string, out io.Writer) error {
			flags, err := fieldFlags(addCmd.Flags())
			if err != nil {
				return err
			}
			var opts AddOptions
			if opts.AllowFileOverlap, err = addCmd.Flags().GetBool(ticketspec.AllowFileOverlapFlag); err != nil {
				return err
			}
			if opts.AllowClaimMisses, err = addCmd.Flags().GetBool(AllowClaimMissesFlag); err != nil {
				return err
			}
			if opts.NoMockCheck, err = addCmd.Flags().GetBool(NoMockCheckFlag); err != nil {
				return err
			}
			if opts.OpenDifferences, err = addCmd.Flags().GetBool(OpenDifferencesFlag); err != nil {
				return err
			}
			epicPath, parent, err := ticketref.ResolveAddTarget(d.Env, arg, addParent)
			if err != nil {
				return err
			}
			if addBody == "" {
				if opts.OpenDifferences {
					return fmt.Errorf("--%s needs --body", OpenDifferencesFlag)
				}
				if len(flags.set) > 0 {
					return fmt.Errorf("field flags need --body; fill a stub's fields in with `tickets set`")
				}
				return runTicketsAdd(d, epicPath, parent, addSlug, out)
			}
			body, err := cmdbase.ReadBodyArg(d.Stdin, addBody)
			if err != nil {
				return err
			}
			return runTicketsAddBody(d, epicPath, parent, addSlug, body, flags, opts, addJSON, out, d.Stderr)
		})
	addCmd.Long = addCmd.Short + `.

There is no --title flag. The title is the first "# " heading line of the body
(lines inside code fences do not count); a leading "<id> — " in it is cut off
when the title is shown. A body with no "# " line takes its title from the
--slug words, humanized. Body shape:

  # Fix the thing

  ## What to build
  ...`
	addCmd.Flags().String("blocked-by", "", "with --body, set blocked_by (comma-separated ticket IDs; omitted means none)")
	addCmd.Flags().String("type", "", "with --body, set the type field (default implement)")
	addCmd.Flags().String("expected-context-window", "", "with --body, set expected_context_window")
	addCmd.Flags().String("commitless", "", "with --body, set commitless (true/false)")
	addCmd.Flags().String("category", "", "with --body, set category (bug or idea)")
	addCmd.Flags().StringVar(&addParent, "parent", "", "allocate a lettered child of this ticket ID (or, if parent is itself lettered, one numeric level past it)")
	addCmd.Flags().StringVar(&addSlug, "slug", "", "descriptive filename slug, e.g. \"wire-tree-model-selection\" (required; the stub is written to <id>-<slug>.md)")
	addCmd.Flags().StringVar(&addBody, "body", "", "ticket body, or - to read it from stdin; the ticket is written open and printed by address")
	addCmd.Flags().BoolVar(&addJSON, "json", false, "with --body, emit {address, path} JSON")
	addCmd.Flags().Bool(ticketspec.AllowFileOverlapFlag, false, "with --body, add even when the ticket and one it isn't chained to name the same file in ## Where to look or ## Test seams")
	addCmd.Flags().Bool(AllowClaimMissesFlag, false, "with --body, add an implement or research ticket even when the claim lint finds a miss")
	addCmd.Flags().Bool(NoMockCheckFlag, false, "with --parent, do not take the parent's unsettled mock states; the next child added takes them")
	addCmd.Flags().Bool(OpenDifferencesFlag, false, "with --parent and --body, move only the parent's mock states with open differences to the child; one such child per chain")
	return addCmd
}

func newTicketsSectionCmd(d Deps) *cobra.Command {
	var sectionJSON, sectionClear, sectionAppend bool
	cmd := &cobra.Command{
		Use:   "section [flags] <addr|path> <heading> [<content|->]",
		Short: "print (2 args) or replace/append (3 args) one ## section of a ticket's body; content from the argument or stdin (-)",
		Long: "With <addr> and <heading> only, prints the section (same as show --section).\n" +
			"For one ticket it prints only the section text. For an epic it puts each ticket's address and title above its section.\n" +
			"With content, replaces or appends the section; empty or whitespace-only content is refused.\n" +
			"With --append, the content is added to the end of the section after a blank line (a missing section is created).\n" +
			"To blank a section on purpose: gx tickets section --clear <addr> <heading>.\n" +
			"Flags go before the address: gx tickets section --append <addr> <heading> -",
		Args: func(c *cobra.Command, args []string) error {
			if wantsSectionHelp(args) {
				return nil
			}
			if len(args) > 3 {
				return fmt.Errorf("accepts at most 3 args, received %d: put flags before the address; a heading with spaces must be quoted", len(args))
			}
			if err := refuseFlagShaped(args); err != nil {
				return err
			}
			if sectionClear {
				return cobra.ExactArgs(2)(c, args)
			}
			return cobra.RangeArgs(2, 3)(c, args)
		},
		RunE: func(c *cobra.Command, args []string) error {
			if wantsSectionHelp(args) {
				return c.Help()
			}
			if len(args) == 2 && !sectionClear {
				cwd, err := d.Getwd()
				if err != nil {
					return err
				}
				return runTicketsShow(d.dirs(), cwd, args[0], showOptions{Section: args[1]}, c.OutOrStdout(), c.ErrOrStderr())
			}
			path, err := ticketref.ResolveWriteRef(d.dirs(), d.Getwd, args[0])
			if err != nil {
				return err
			}
			content := ""
			if !sectionClear {
				if content, err = cmdbase.ReadBodyArg(d.Stdin, args[2]); err != nil {
					return err
				}
			}
			opts := sectionOptions{Clear: sectionClear, Append: sectionAppend, JSON: sectionJSON}
			return runTicketsSection(d, path, args[1], content, opts, c.OutOrStdout())
		},
	}
	cmd.Flags().BoolVar(&sectionJSON, "json", false, "emit {address, path} JSON")
	cmd.Flags().BoolVar(&sectionClear, "clear", false, "blank the section (takes no content)")
	cmd.Flags().BoolVar(&sectionAppend, "append", false, "add the content to the end of the section, after a blank line, keeping the existing text")
	// Content is free text that often starts with "-" (a markdown list), so
	// flags must come before the positional args.
	cmd.Flags().SetInterspersed(false)
	cmd.MarkFlagsMutuallyExclusive("append", "clear")
	return cmd
}

// One token such as "--exists" is a mistyped flag, not text; "---" or a
// sentence that starts with a flag still counts as text.
var flagShapedRe = regexp.MustCompile(`^--[A-Za-z][^\s\p{Z}]*$`)

// wantsSectionHelp covers -h/--help after the address, which cobra does not
// read as a flag there.
func wantsSectionHelp(args []string) bool {
	return (len(args) == 2 || len(args) == 3) &&
		slices.ContainsFunc(args[1:], func(a string) bool { return a == "-h" || a == "--help" })
}

// refuseFlagShaped checks the heading and content args of `tickets section`.
func refuseFlagShaped(args []string) error {
	for i, arg := range args {
		if i == 0 || !flagShapedRe.MatchString(arg) {
			continue
		}
		as := "heading"
		if i == 2 {
			as = "content"
		}
		hint := ""
		if arg == "--exists" {
			hint = "; to test for a section: gx tickets show <addr> --section <heading> --exists"
		}
		return fmt.Errorf("%s after the address would be taken as the %s: put flags before the address, or pass literal text through stdin (-)%s", arg, as, hint)
	}
	return nil
}

func newTicketsShowCmd(d Deps) *cobra.Command {
	var showJSON, showBrief, showExists, showNextID bool
	var showSection, showTickets string
	cmd := &cobra.Command{
		Use: "show <addr>",
		// Agents keep guessing `gx tickets list <epic>`.
		Aliases: []string{"list"},
		Short:   "print a ticket (project:epic/06, epic/06 or 06) or an epic and its tickets (project:epic or epic)",
		Args:    cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cwd, err := d.Getwd()
			if err != nil {
				return err
			}
			if showNextID {
				return showEpicNextID(d.dirs(), cwd, args[0], c.OutOrStdout())
			}
			opts := showOptions{JSON: showJSON, Brief: showBrief, Section: showSection, Tickets: showTickets, Exists: showExists}
			return runTicketsShow(d.dirs(), cwd, args[0], opts, c.OutOrStdout(), c.ErrOrStderr())
		},
	}
	cmd.Flags().BoolVar(&showJSON, "json", false, "emit structured JSON instead of text")
	cmd.Flags().StringVar(&showSection, "section", "", "print only this ## section: for one ticket just its text, for an epic each ticket's address and title above its section (use it instead of hand-built sed or head loops)")
	cmd.Flags().BoolVar(&showExists, "exists", false, "with --section, print nothing and exit 0 if the section is present (on the ticket, or on any ticket of the epic), 1 if not")
	cmd.Flags().StringVar(&showTickets, "tickets", "", "with --section on an epic, only these tickets: numbers, numeric ranges and single lettered ids, e.g. 15-18,20,21a")
	cmd.Flags().BoolVar(&showBrief, "brief", false, "with an epic address, print only the ticket lines (address, status, type, title)")
	cmd.MarkFlagsMutuallyExclusive("json", "section")
	cmd.MarkFlagsMutuallyExclusive("brief", "json")
	cmd.MarkFlagsMutuallyExclusive("brief", "section")
	cmd.Flags().BoolVar(&showNextID, "next-id", false, "with an epic address, print one line: the highest ticket id and the number of open tickets (not done or cancelled)")
	for _, other := range []string{"json", "brief", "section", "tickets", "exists"} {
		cmd.MarkFlagsMutuallyExclusive("next-id", other)
	}
	return cmd
}

func newTicketsLogCmd(d Deps) *cobra.Command {
	var eventType string
	cmd := &cobra.Command{
		Use:   "log <addr>",
		Short: "print a ticket's raw log events, one JSON object per line",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cwd, err := d.Getwd()
			if err != nil {
				return err
			}
			return runTicketsLog(d.dirs(), cwd, args[0], eventType, c.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&eventType, "type", "", "only events of this type, e.g. pause.question")
	return cmd
}

func newTicketsRootCmd(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "root",
		Short: "print the ticket root (in the ticket store, or .scratch before migrate) for the current repo",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			cwd, err := d.Getwd()
			if err != nil {
				return err
			}
			return runTicketsRoot(d.dirs(), cwd, c.OutOrStdout())
		},
	}
}

func newTicketsEpicsCmd(d Deps) *cobra.Command {
	var mapsOnly, backlogsOnly, initiativesOnly bool
	cmd := &cobra.Command{
		Use:   "epics",
		Short: "print bare epic slugs under the current repo's ticket root",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			cwd, err := d.Getwd()
			if err != nil {
				return err
			}
			return runTicketsEpics(d.dirs(), cwd, c.OutOrStdout(), mapsOnly, backlogsOnly, initiativesOnly)
		},
	}
	cmd.Flags().BoolVar(&mapsOnly, "maps", false, "only print epics with ticket.md kind: map")
	cmd.Flags().BoolVar(&backlogsOnly, "backlogs", false, "only print epics with ticket.md kind: backlog")
	cmd.Flags().BoolVar(&initiativesOnly, "initiatives", false, "only print epics with ticket.md kind: initiative")
	return cmd
}
