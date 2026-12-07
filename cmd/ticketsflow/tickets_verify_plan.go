package ticketsflow

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/slicelookup"
	"github.com/elentok/gx/tickets/ticketspec"
)

func newTicketsVerifyPlanCmd(d Deps) *cobra.Command {
	var planPath, manifestPath string
	var table bool
	c := &cobra.Command{
		Use:   "verify-plan <project:epic> --plan <plan.yaml> [--manifest <manifest.yaml>] | --table",
		Short: "pack a verify plan into verify tickets, or print the estimate table",
		Long: `Each story's Verification entry is read from the spec's ## Verification section.
A numbered item ("3. ...") wins. Otherwise the entry is the whole group block whose
heading line (outside any list) ends in "(stories A to B[, C][, D to E ...][, including ...])" (or "(story A)") with the story in any range or equal to a single number. The
block runs to the next group heading or the end of the section. A story with neither
fails with "has no entry in ## Verification".

A story number may end in one lower-case letter ("36a"). A range holds it when its
number is inside the range; a single "36" does not. A heading that names "36a", as a
single or in its including list, holds it and wins over a range.

Without a testutil/gxfixture directory, the plan's scenario and mock states are
dropped, with a note.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if table {
				ticketspec.WriteEstimateTable(c.OutOrStdout())
				return nil
			}
			if len(args) != 1 || planPath == "" {
				return fmt.Errorf("verify-plan needs <project:epic> and --plan <plan.yaml>, or --table")
			}
			cwd, err := d.Getwd()
			if err != nil {
				return err
			}
			return runVerifyPlan(d, cwd, args[0], planPath, manifestPath, c.OutOrStdout())
		},
	}
	c.Flags().StringVar(&planPath, "plan", "", "the verify plan (YAML)")
	c.Flags().StringVar(&manifestPath, "manifest", "", "publish manifest to append the verify entries to (created when missing); body files go next to it")
	c.Flags().BoolVar(&table, "table", false, "print the estimate table and exit")
	return c
}

// specPathFor is the spec of a Slice epic: docs/specs/<design>.md.
func specPathFor(d Deps, cwd, epicArg string) (string, error) {
	projectDir, _, name, err := tickets.ResolveEpicTarget(d.dirs(), cwd, epicArg)
	if err != nil {
		return "", err
	}
	design, ok, err := slicelookup.DesignOf(projectDir, name)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("epic %q is not a Slice of any Design, so it has no spec at docs/specs/<design>.md", name)
	}
	return ticketspec.SpecPath(design), nil
}

func runVerifyPlan(d Deps, cwd, epicArg, planPath, manifestPath string, w io.Writer) error {
	data, err := os.ReadFile(planPath)
	if err != nil {
		return err
	}
	plan, err := ticketspec.ParseVerifyPlan(data)
	if err != nil {
		return err
	}
	specPath, err := specPathFor(d, cwd, epicArg)
	if err != nil {
		return err
	}
	spec, err := os.ReadFile(filepath.Join(cwd, specPath))
	if err != nil {
		return err
	}
	if info, err := os.Stat(filepath.Join(cwd, "testutil", "gxfixture")); err != nil || !info.IsDir() {
		if dropped := plan.DropFixtureItems(); dropped != "" {
			fmt.Fprintf(w, "no testutil/gxfixture: dropped %s\n", dropped)
		}
	}
	built, err := ticketspec.BuildVerifyTickets(plan, string(spec), filepath.ToSlash(specPath))
	if err != nil {
		return err
	}
	if manifestPath != "" {
		if err := writeVerifyManifest(manifestPath, built); err != nil {
			return err
		}
	}
	for _, e := range built {
		fmt.Fprintf(w, "%s: window=%dK", e.Slug, e.ExpectedContextWindow/1000)
		if len(e.BlockedBy) > 0 {
			fmt.Fprintf(w, " blocked_by=%s", strings.Join(e.BlockedBy, ","))
		}
		if len(e.Stories) > 0 {
			fmt.Fprintf(w, " stories=%v", e.Stories)
		}
		if e.Note != "" {
			fmt.Fprintf(w, " (%s)", e.Note)
		}
		fmt.Fprintln(w)
	}
	return nil
}

// writeVerifyManifest writes the body files next to the manifest, then appends
// the entries to it.
func writeVerifyManifest(path string, ts []ticketspec.VerifyTicket) error {
	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	out, err := ticketspec.AppendManifest(existing, ts)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	for _, t := range ts {
		if err := os.WriteFile(filepath.Join(dir, t.BodyFileName()), []byte(t.Body), 0o644); err != nil {
			return err
		}
	}
	return os.WriteFile(path, out, 0o644)
}
