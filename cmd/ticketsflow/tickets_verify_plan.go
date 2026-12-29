package ticketsflow

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/slicelookup"
	sliceslist "github.com/elentok/gx/tickets/slices"
	"github.com/elentok/gx/tickets/ticketspec"
	"github.com/elentok/gx/tickets/verifycover"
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

For a Design split into Slices, run it once per Slice, with that Slice's epic
name and story numbers. The entries are named verify-s<n>... and replace only
that Slice's earlier ones. A pure refactor Slice gets no verify ticket.

Every line of the spec's Mock states list must be named by the mock_states of at
least one story, including a state that no story's Verification entry mentions.
In a split, this is checked once every other Slice has a saved plan.

Without a testutil/gxfixture directory, the plan's scenario and mock states are
dropped, with a note. When --manifest is set, the normalized plan is saved in
the Design's tracker directory for verify-parts --selection.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if table {
				writeVerifyEstimateTable(c.OutOrStdout())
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

func writeVerifyEstimateTable(w io.Writer) {
	collectLine := fmt.Sprintf("%-18s %s + %s/part\n", "collect estimate", formatK(ticketspec.VerifyCollectBaseTokens), formatK(ticketspec.VerifyCollectPartTokens))
	rows := []struct {
		name   string
		tokens int
		after  string
	}{
		{"web flow", ticketspec.WebFlowTokens, ""},
		{"CLI check", ticketspec.CLICheckTokens, ""},
		{"Go test run", ticketspec.GoTestRunTokens, ""},
		{"skill quote", ticketspec.SkillQuoteTokens, ""},
		{"mock state", ticketspec.MockStateTokens, ""},
		{"part base", ticketspec.VerifyPartBaseTokens, collectLine},
		{"split limit", ticketspec.VerifySplitLimitTokens, ""},
	}
	for _, r := range rows {
		fmt.Fprintf(w, "%-18s %dK\n%s", r.name, r.tokens/1000, r.after)
	}
}

func formatK(n int) string {
	if n%1000 == 0 {
		return fmt.Sprintf("%dK", n/1000)
	}
	return fmt.Sprintf("%.1fK", float64(n)/1000)
}

// verifyTarget is the epic that verification runs for. design is set for a Slice.
type verifyTarget struct {
	projectDir, project, epic, design string
	// position is the Slice's 1-based place in split, or 0 when the Design's
	// draft manifest does not split it into this Slice.
	position int
	split    ticketspec.ManifestSplit
}

func (t verifyTarget) designDir() string { return filepath.Join(t.projectDir, t.design) }

func (t verifyTarget) retainedPlanPath() string {
	return verifycover.RetainedPlanPath(t.designDir(), t.epic)
}

func resolveVerifyTarget(d Deps, cwd, epicArg string) (verifyTarget, error) {
	var t verifyTarget
	projectDir, project, name, err := tickets.ResolveEpicTarget(d.dirs(), cwd, epicArg)
	if err != nil {
		return t, err
	}
	t.projectDir, t.project, t.epic = projectDir, project, name
	design, ok, err := slicelookup.DesignOf(projectDir, name)
	if err != nil {
		return t, err
	}
	if !ok {
		return t, nil
	}
	t.design = design
	manifest, err := ticketspec.LoadManifest(ticketspec.DraftManifestPath(filepath.Join(projectDir, design)))
	if errors.Is(err, fs.ErrNotExist) {
		return t, nil
	}
	if err != nil {
		return t, err
	}
	if len(manifest.Slices) > 1 {
		t.split = manifest.ManifestSplit
		t.position = 1 + slices.IndexFunc(t.split.Slices, func(s ticketspec.SliceRecord) bool { return s.Epic == name })
	}
	return t, nil
}

// notASlice is the refusal for an epic of no Design. For the command address of
// a Design it names the Slices to run instead.
func notASlice(projectDir, name string) error {
	if base, manifest := ticketspec.DesignDrafts(projectDir, name); manifest != "" && base != name {
		dir := filepath.Join(projectDir, base)
		entry := tickets.LoadEpicTicketMD(dir)
		planned, err := sliceslist.ReadPlanned(dir)
		if err != nil {
			return fmt.Errorf("epic %q: cannot tell which Slices Design %q plans: %w", name, base, err)
		}
		if list := sliceslist.Of(base, cmp.Or(entry.BranchName, base), entry.Slices, planned); len(list) > 1 {
			names := make([]string, len(list))
			for i, s := range list {
				names[i] = s.Epic
			}
			return fmt.Errorf("epic %q is not a Slice of Design %q, which is split: run verify-plan for each of %s", name, base, strings.Join(names, ", "))
		} else if list[0].Epic != name {
			return fmt.Errorf("epic %q is not a Slice of Design %q: run verify-plan for %s", name, base, list[0].Epic)
		}
	}
	return fmt.Errorf("epic %q is not a Slice of any Design, so it has no spec at docs/specs/<design>.md", name)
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
	target, err := resolveVerifyTarget(d, cwd, epicArg)
	if err != nil {
		return err
	}
	if target.design == "" {
		return notASlice(target.projectDir, target.epic)
	}
	if target.position > 0 {
		if err := target.split.CheckSliceStories(target.position, plan, target.project); err != nil {
			return err
		}
	}
	specPath := ticketspec.SpecPath(target.design)
	spec, err := os.ReadFile(filepath.Join(cwd, specPath))
	if err != nil {
		return err
	}
	info, err := os.Stat(filepath.Join(cwd, "testutil", "gxfixture"))
	hasFixture := err == nil && info.IsDir()
	if !hasFixture {
		if dropped := plan.DropFixtureItems(); dropped != "" {
			fmt.Fprintf(w, "no testutil/gxfixture: dropped %s\n", dropped)
		}
	}
	built, err := ticketspec.BuildVerifyTickets(plan, string(spec), filepath.ToSlash(specPath))
	if err != nil {
		return err
	}
	if hasFixture {
		if err := verifycover.Check(target.designDir(), target.position, target.split, plan, string(spec)); err != nil {
			return err
		}
	}
	if target.position > 0 {
		ticketspec.InSlice(built, sliceslist.Number(target.design, target.epic), target.position)
	}
	if manifestPath != "" {
		if err := writeVerifyManifest(manifestPath, built); err != nil {
			return err
		}
		if err := retainVerifyPlan(target, plan); err != nil {
			return fmt.Errorf("retain verify plan: %w", err)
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

func retainVerifyPlan(target verifyTarget, plan ticketspec.VerifyPlan) error {
	data, err := yaml.Marshal(plan)
	if err != nil {
		return err
	}
	path := target.retainedPlanPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(path, data)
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
