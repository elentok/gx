package ticketsflow

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/claimlint"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketref"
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
			co, err := claimlint.CheckoutAt(cwd)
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

// lintEpicClaims lints the epic's open tickets, or the manifest's entries when
// manifestPath is set, against the checkout, and prints the report.
func lintEpicClaims(d Deps, co claimlint.Checkout, epicPath, manifestPath string, w io.Writer) (ticketspec.LintReport, error) {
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

	report := ticketspec.LintClaims(entries, existing, co.Env(d.CommandTree()))
	printLintReport(w, co.Commit, report)
	return report, nil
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
	for _, f := range r.Pending {
		fmt.Fprintf(w, "pending: %s: %s\n", f.Entry, f.Text)
	}
	for _, s := range r.Skipped {
		fmt.Fprintf(w, "skipped: %s\n", s)
	}
}
