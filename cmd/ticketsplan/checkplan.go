package ticketsplan

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketsdraft"
	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/tickets/ticketspec"
)

const checkReportName = "plan-check.md"

func newCheckPlanCmd(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "check-plan <project:epic>",
		Short: "check the mechanical points of a Design's spec and ticket plan, and write a report",
		Long: "Check docs/specs/<epic>.md and docs/specs/<epic>.tickets.yaml of the checkout:\n" +
			"named paths, functions, gx commands, test names and flow ids; every user story in a\n" +
			"ticket and in Verification; every mock state; blockers; ticket sizes, writer groups\n" +
			"and file overlaps. The report goes to the map's drafts folder. Exits 1 on a miss.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return d.runCheckPlan(args[0], c.OutOrStdout())
		},
	}
}

func (d Deps) runCheckPlan(epicArg string, w io.Writer) error {
	t, err := d.resolve(epicArg)
	if err != nil {
		return err
	}
	plan, _, err := t.readPlan()
	if err != nil {
		return err
	}
	spec, err := os.ReadFile(filepath.Join(t.co.Root, t.specRel))
	if err != nil {
		return err
	}
	states, err := mockStates(filepath.Join(t.mapDir(), "mocks"))
	if err != nil {
		return err
	}
	_, fixtureErr := os.Stat(filepath.Join(t.co.Root, "testutil", "gxfixture"))
	findings := ticketspec.PlanCheck{
		Plan: plan, Spec: string(spec), SpecPath: t.specRel, MockStates: states, Fixtures: fixtureErr == nil,
	}.Check()

	env := t.co.Env(d.CommandTree())
	findings.Misses = append(findings.Misses, claimProofMisses(plan, t.co.Root)...)
	// A name the spec marks as new, or a ticket creates, need not exist.
	planned := string(spec) + "\n" + plan.PlannedNames("")
	specMisses := append(ticketspec.ClaimMisses(string(spec), env, planned), ticketspec.UnknownTestNames(string(spec), env, planned)...)
	for _, m := range specMisses {
		findings.Misses = append(findings.Misses, "spec: "+m)
	}
	found := ticketsdraft.Lookup(&plan, t.co, ticketsdraft.LookupOptions{
		// Only existence matters here, so no gopls caller lists.
		Env: env, Environ: d.Env.Env, NoGopls: true,
		// Before the checker has run, the writer's own verdict stands in.
		Fact: func(c ticketspec.CodeClaim) bool { return c.Status == ticketspec.ClaimVerified },
	})
	findings.Misses = append(findings.Misses, found.Misses...)
	overlaps := plan.FileOverlapMisses(filepath.Join(t.projectDir, t.design+"-impl"), func(dt ticketspec.DraftTicket) string {
		return ticketspec.RenderDraftBody(dt, plan.Scenario, ticketspec.WriterParts{})
	})
	for _, m := range overlaps {
		findings.Misses = append(findings.Misses, "overlap: "+m)
	}
	report := t.report(checkReportName)
	if err := os.MkdirAll(filepath.Dir(report), 0o755); err != nil {
		return err
	}
	text := renderCheckReport(t, findings)
	if err := fsutil.WriteFileAtomic(report, []byte(text)); err != nil {
		return err
	}
	fmt.Fprintf(w, "report: %s\n%s", report, text)
	if len(findings.Misses) > 0 {
		return &cmdbase.ExitError{Code: 1}
	}
	return nil
}

func renderCheckReport(t target, f ticketspec.PlanFindings) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Plan check: %s:%s\n\nChecked %s and %s at %s.\n\n## Misses (%d)\n\n",
		t.project, t.design, t.specRel, t.planRel, t.co.Commit, len(f.Misses))
	list := func(items []string) {
		if len(items) == 0 {
			b.WriteString("none\n")
		}
		for _, it := range items {
			fmt.Fprintf(&b, "- %s\n", it)
		}
	}
	list(f.Misses)
	b.WriteString("\n## Notes\n\n")
	list(f.Notes)
	return b.String()
}

// mockStates are the states drawn in the HTML mocks of dir.
func mockStates(dir string) ([]ticketspec.MockState, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.html"))
	if err != nil {
		return nil, err
	}
	var out []ticketspec.MockState
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		out = append(out, ticketspec.MockStatesOf(filepath.Base(f), string(data))...)
	}
	return out, nil
}

// claimProofMisses checks that what each claim cites as proof exists: the file,
// the function in it and the commit.
func claimProofMisses(plan ticketspec.DraftPlan, root string) []string {
	var misses []string
	commits := map[string]bool{}
	for _, c := range plan.Claims {
		if c.NeedsRun {
			continue
		}
		miss := func(format string, a ...any) {
			misses = append(misses, "claim "+c.ID+": "+fmt.Sprintf(format, a...))
		}
		if c.Commit != "" {
			ok, seen := commits[c.Commit]
			if !seen {
				_, err := git.ResolveCommitish(root, c.Commit)
				ok = err == nil
				commits[c.Commit] = ok
			}
			if !ok {
				miss("no commit %s", c.Commit)
			}
		}
		if c.File == "" {
			continue
		}
		path := c.File
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			miss("no file %s", c.File)
			continue
		}
		// A method may be written Type.Method.
		name := c.Func[strings.LastIndex(c.Func, ".")+1:]
		if name != "" && !regexp.MustCompile(`(^|\W)`+regexp.QuoteMeta(name)+`($|\W)`).Match(data) {
			miss("%s does not name %s", c.File, c.Func)
		}
	}
	return misses
}
