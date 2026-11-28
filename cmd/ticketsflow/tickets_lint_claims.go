package ticketsflow

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketspec"
)

func newTicketsLintClaimsCmd(d Deps) *cobra.Command {
	var manifest string
	c := &cobra.Command{
		Use:   "lint-claims <project:epic> [--manifest <file>]",
		Short: "check that the commands, paths, tests and flows a ticket quotes exist",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cwd, err := d.Getwd()
			if err != nil {
				return err
			}
			co, err := checkoutAt(cwd)
			if err != nil {
				return err
			}
			report, err := lintEpicClaims(d, co, ticketref.ResolveEpicArg(d.dirs(), args[0], cwd), manifest, c.OutOrStdout())
			if err != nil {
				return err
			}
			if report.Refused() {
				return &cmdbase.ExitError{Code: 1}
			}
			return nil
		},
	}
	c.Flags().StringVar(&manifest, "manifest", "", "lint the tickets of this publish manifest instead of the epic's")
	return c
}

// checkout is what a run reads from the git checkout, resolved once so that
// every step reports against the same commit.
type checkout struct {
	root, commit string
	topDirs      []string
}

func checkoutAt(cwd string) (checkout, error) {
	root, err := git.Toplevel(cwd)
	if err != nil {
		return checkout{}, err
	}
	commit, err := git.ShortHead(root)
	if err != nil {
		return checkout{}, err
	}
	return checkout{root: root, commit: commit, topDirs: topLevelDirs(root)}, nil
}

// lintEpicClaims lints the epic's open tickets, or the manifest's entries when
// manifestPath is set, against the checkout, and prints the report.
func lintEpicClaims(d Deps, co checkout, epicPath, manifestPath string, w io.Writer) (ticketspec.LintReport, error) {
	epic := tickets.LoadEpicAt(epicPath)
	var existing, entries []ticketspec.LintEntry
	var ids []string
	for _, t := range epic.Tickets {
		ids = append(ids, t.DisplayNumber())
		e := ticketspec.LintEntry{Name: t.DisplayNumber(), Type: t.Type, Body: t.Body, BlockedBy: t.BlockedBy}
		existing = append(existing, e)
		if manifestPath == "" && t.Status != string(schema.StatusDone) {
			entries = append(entries, e)
		}
	}
	if manifestPath != "" {
		m, err := ticketspec.ParseManifest(manifestPath, ids)
		if err != nil {
			return ticketspec.LintReport{}, err
		}
		for _, e := range m.Entries {
			entries = append(entries, ticketspec.LintEntry{Name: e.Slug, Type: e.Type, Body: e.Body, BlockedBy: e.BlockedBy})
		}
	}

	env := ticketspec.LintEnv{
		Root:    co.root,
		Command: commandChecker(d.CommandTree()),
		GoTests: ticketspec.LoadGoTestNames(co.root),
		Flows:   ticketspec.LoadFlowCatalog(co.root),
		TopDirs: co.topDirs,

		Basenames: ticketspec.LoadBasenames(co.root),
	}
	report := ticketspec.LintClaims(entries, existing, env)
	printLintReport(w, co.commit, report)
	return report, nil
}

func topLevelDirs(root string) []string {
	entries, _ := os.ReadDir(root)
	var dirs []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			dirs = append(dirs, e.Name())
		}
	}
	return dirs
}

var subcommandWordRe = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// commandChecker walks gx's command tree. A word that is not a subcommand is an
// argument unless it looks like a subcommand name, so `gx tickets show a/01` is
// fine and `gx tickets nosuch` is not.
func commandChecker(root *cobra.Command) func(words, flags []string) []ticketspec.CommandProblem {
	return func(words, flags []string) []ticketspec.CommandProblem {
		cur := root
		for i, w := range words {
			next := findSubcommand(cur, w)
			if next == nil {
				// A passthrough command's tool name: the rest goes to the tool.
				if cur.DisableFlagParsing && slices.Contains(cur.ValidArgs, w) {
					return nil
				}
				if len(cur.Commands()) > 0 && subcommandWordRe.MatchString(w) {
					return []ticketspec.CommandProblem{{Words: words[:i+1], Text: fmt.Sprintf("no such command %q", w)}}
				}
				break
			}
			cur = next
		}
		// Its flags belong to the tool it runs (`gx brief -C webui vitest --x`).
		if cur.DisableFlagParsing {
			return nil
		}
		var out []ticketspec.CommandProblem
		for _, f := range flags {
			name := strings.TrimPrefix(f, "--")
			if name != "help" && !flagDefined(cur, name) {
				out = append(out, ticketspec.CommandProblem{Words: words, Flag: f, Text: fmt.Sprintf("no such flag %s", f)})
			}
		}
		return out
	}
}

func findSubcommand(c *cobra.Command, name string) *cobra.Command {
	for _, s := range c.Commands() {
		if s.Name() == name || slices.Contains(s.Aliases, name) {
			return s
		}
	}
	return nil
}

func flagDefined(c *cobra.Command, name string) bool {
	for p := c; p != nil; p = p.Parent() {
		if p.Flags().Lookup(name) != nil || p.PersistentFlags().Lookup(name) != nil {
			return true
		}
	}
	return false
}

func printLintReport(w io.Writer, commit string, r ticketspec.LintReport) {
	fmt.Fprintf(w, "lint-claims: checked the current checkout's working tree at %s\n", commit)
	for _, f := range r.Misses {
		fmt.Fprintf(w, "miss: %s: %s\n", f.Entry, f.Text)
	}
	for _, f := range r.Warnings {
		fmt.Fprintf(w, "warning: %s: %s\n", f.Entry, f.Text)
	}
	for _, f := range r.Planned {
		fmt.Fprintf(w, "planned: %s: %s\n", f.Entry, f.Text)
	}
	for _, s := range r.Skipped {
		fmt.Fprintf(w, "skipped: %s\n", s)
	}
}
