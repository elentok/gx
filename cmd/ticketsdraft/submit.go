package ticketsdraft

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/claimlint"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockcheck"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketspec"
)

func newTicketsDraftSubmitCmd(d Deps) *cobra.Command {
	var manifest string
	c := &cobra.Command{
		Use:   "submit <project:epic> <slug> [--manifest <manifest.yaml>]",
		Short: "check one written ticket body and record it in the progress file",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			cwd, err := d.Getwd()
			if err != nil {
				return err
			}
			return d.runDraftSubmit(cwd, args[0], manifest, args[1], c.OutOrStdout())
		},
	}
	c.Flags().StringVar(&manifest, "manifest", "", "the manifest `draft` wrote; only for an epic with no Design")
	return c
}

// runDraftSubmit hands in the body of slug: it is counted as written, or
// refused with its problems and a non-zero exit.
func (d Deps) runDraftSubmit(cwd, epicArg, manifest, slug string, w io.Writer) error {
	target, err := d.resolveDraftTarget(cwd, epicArg, manifest)
	if err != nil {
		return err
	}
	if _, err := os.Stat(target.manifest); err != nil {
		return fmt.Errorf("no draft manifest; run `gx tickets draft` first: %w", err)
	}
	unlock, err := ticketspec.LockProgress(target.manifest)
	if err != nil {
		return err
	}
	defer unlock()

	progress, err := ticketspec.ReadProgress(target.manifest)
	if err != nil {
		return err
	}
	row := progress.Ticket(slug)
	if row == nil {
		return fmt.Errorf("%q is not a drafted ticket of %s; run `gx tickets draft` first", slug, target.manifest)
	}
	co, err := claimlint.CheckoutAt(cwd)
	if err != nil {
		return err
	}
	checker, err := d.newHandInChecker(co, target)
	if err != nil {
		return err
	}
	result, err := checker.check(slug)
	if err != nil {
		return err
	}
	row.State, row.Problems = result.state(), result.problems
	if err := ticketspec.WriteProgress(target.manifest, progress); err != nil {
		return err
	}
	for _, n := range result.notes {
		fmt.Fprintln(w, n)
	}
	if row.State == ticketspec.ProgressWritten {
		fmt.Fprintf(w, "%s: written\n", slug)
		return nil
	}
	printRefused(w, slug, result.problems)
	return &cmdbase.ExitError{Code: 1}
}

func printRefused(w io.Writer, slug string, problems []string) {
	fmt.Fprintf(w, "%s: refused, %d problem(s)\n", slug, len(problems))
	for _, p := range problems {
		fmt.Fprintf(w, "- %s\n", p)
	}
}

// handInChecker holds what the checks of one manifest's bodies share.
type handInChecker struct {
	target  draftTarget
	env     ticketspec.LintEnv
	entries []ticketspec.ManifestEntry
	// all is every ticket a blocked_by can name: the epic's and the manifest's.
	all []ticketspec.LintEntry
}

// newHandInChecker reads the manifest's bodies. Unlike publish it does not
// require them to be complete: other writers are still on theirs.
func (d Deps) newHandInChecker(co claimlint.Checkout, target draftTarget) (*handInChecker, error) {
	entries, err := ticketspec.LoadEntries(target.manifest)
	if err != nil {
		return nil, err
	}
	c := &handInChecker{target: target, env: co.Env(d.CommandTree()), entries: entries}
	for _, t := range tickets.LoadEpicAt(filepath.Join(target.projectDir, target.epic)).Tickets {
		c.all = append(c.all, ticketspec.LintEntry{Name: t.DisplayNumber(), Type: t.Type, Body: t.Body, BlockedBy: t.BlockedBy})
	}
	for i := range c.entries {
		e := &c.entries[i]
		// A missing body is reported when its own ticket is checked.
		if body, err := os.ReadFile(c.bodyPath(*e)); err == nil {
			e.Body = string(body)
		}
		c.all = append(c.all, ticketspec.LintEntry{Name: e.Slug, Type: e.Type, Body: e.Body, BlockedBy: e.BlockedBy})
	}
	return c, nil
}

func (c *handInChecker) bodyPath(e ticketspec.ManifestEntry) string {
	return filepath.Join(c.target.dir(), e.BodyFile)
}

type handInResult struct {
	// problems refuse the body; notes are printed and refuse nothing.
	problems, notes []string
}

func (r handInResult) state() ticketspec.ProgressState {
	if len(r.problems) > 0 {
		return ticketspec.ProgressRefused
	}
	return ticketspec.ProgressWritten
}

// check runs on one body every check of publish that its writer can fix.
func (c *handInChecker) check(slug string) (handInResult, error) {
	var r handInResult
	for _, e := range c.entries {
		if e.Slug != slug {
			continue
		}
		if _, err := os.Stat(c.bodyPath(e)); err != nil {
			return r, fmt.Errorf("%s: %w", slug, err)
		}
		for _, section := range []string{"What to build", "Acceptance criteria"} {
			if schema.Section(e.Body, section) == "" {
				r.problems = append(r.problems, fmt.Sprintf("## %s is empty", section))
			}
		}
		entry := ticketspec.LintEntry{Name: e.Slug, Type: e.Type, Body: e.Body, BlockedBy: e.BlockedBy}
		report := ticketspec.LintClaims([]ticketspec.LintEntry{entry}, c.all, c.env)
		for _, f := range report.Misses {
			if f.Refuses {
				r.problems = append(r.problems, f.Text)
			} else {
				r.notes = append(r.notes, "warning: "+f.Text)
			}
		}
		for _, f := range report.Warnings {
			r.notes = append(r.notes, "warning: "+f.Text)
		}
		for _, f := range report.Pending {
			r.notes = append(r.notes, "pending: "+f.Text)
		}
		r.problems = append(r.problems, ticketspec.RefProblems(c.entries, slug)...)
		r.problems = append(r.problems, mockcheck.Misses(c.target.projectDir, c.target.base, e.Body)...)
		return r, nil
	}
	return r, fmt.Errorf("%q is not in %s", slug, c.target.manifest)
}
