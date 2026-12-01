// Package claimlint reads what the ticket claim lint checks a body against: the
// git checkout and gx's own command tree. `gx tickets lint-claims`, `publish`
// and `draft` share it; the checks themselves are in tickets/ticketspec.
package claimlint

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/tickets/ticketspec"
)

// Checkout is what a run reads from the git checkout, resolved once so that
// every step reports against the same commit.
type Checkout struct {
	Root, Commit string
	TopDirs      []string
}

// CheckoutAt reads the checkout that holds cwd.
func CheckoutAt(cwd string) (Checkout, error) {
	root, err := git.Toplevel(cwd)
	if err != nil {
		return Checkout{}, err
	}
	commit, err := git.ShortHead(root)
	if err != nil {
		return Checkout{}, err
	}
	return Checkout{Root: root, Commit: commit, TopDirs: topLevelDirs(root)}, nil
}

// Env is what the claim lint looks names up in. commands is gx's command tree.
func (co Checkout) Env(commands *cobra.Command) ticketspec.LintEnv {
	return ticketspec.LintEnv{
		Root:      co.Root,
		Command:   commandChecker(commands),
		GoTests:   ticketspec.LoadGoTestNames(co.Root),
		Flows:     ticketspec.LoadFlowCatalog(co.Root),
		TopDirs:   co.TopDirs,
		Basenames: ticketspec.LoadBasenames(co.Root),
	}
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
