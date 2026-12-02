// Package claimlint runs the ticket claim lint against a git checkout: the
// environment it reads and the check of the gx commands a ticket quotes. Both
// `gx tickets add` and the flow commands (publish, lint-claims) use it.
package claimlint

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketspec"
)

// Checkout is what a run reads from the git checkout, resolved once so that
// every step reports against the same commit.
type Checkout struct {
	Root, Commit string
	TopDirs      []string
}

func CheckoutAt(cwd string) (Checkout, error) {
	root, err := git.Toplevel(cwd)
	if err != nil {
		return Checkout{}, err
	}
	commit, err := git.ShortHead(root)
	if err != nil {
		return Checkout{}, err
	}
	return Checkout{Root: root, Commit: commit, TopDirs: TopLevelDirs(root)}, nil
}

// LintEpic lints the epic's open tickets, or the manifest's entries when
// manifestPath is set, against the checkout, and prints the report. A non-empty
// extra, a ticket about to be added, replaces the open tickets and is linted as
// if it were already in the epic.
func LintEpic(tree *cobra.Command, co Checkout, epicPath, manifestPath string, extra []ticketspec.LintEntry, w io.Writer) (ticketspec.LintReport, error) {
	epic := tickets.LoadEpicAt(epicPath)
	var existing, entries []ticketspec.LintEntry
	var ids []string
	for _, t := range epic.Tickets {
		ids = append(ids, t.DisplayNumber())
		e := ticketspec.LintEntry{Name: t.DisplayNumber(), Type: t.Type, Body: t.Body, BlockedBy: t.BlockedBy}
		existing = append(existing, e)
		if manifestPath == "" && len(extra) == 0 && t.Status != string(schema.StatusDone) {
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
	entries = append(entries, extra...)

	env := ticketspec.LintEnv{
		Root:    co.Root,
		Command: CommandChecker(tree),
		GoTests: ticketspec.LoadGoTestNames(co.Root),
		Flows:   ticketspec.LoadFlowCatalog(co.Root),
		TopDirs: co.TopDirs,

		Basenames: ticketspec.LoadBasenames(co.Root),
	}
	report := ticketspec.LintClaims(entries, existing, env)
	PrintReport(w, co.Commit, report)
	return report, nil
}

func TopLevelDirs(root string) []string {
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

// CommandChecker walks gx's command tree. A word that is not a subcommand is an
// argument unless it looks like a subcommand name, so `gx tickets show a/01` is
// fine and `gx tickets nosuch` is not.
func CommandChecker(root *cobra.Command) func(words, flags []string) []ticketspec.CommandProblem {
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

func PrintReport(w io.Writer, commit string, r ticketspec.LintReport) {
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
