package ticketsdraft

// The progress file is read and written as raw text under a literal name, so
// that these tests pin what other tools read from it.

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketspec"

	"github.com/spf13/cobra"
)

const submitPlan = `scenario: demo
tickets:
  - slug: alpha
    title: Alpha thing
    window: 40000
    entry_symbols: [runAlpha]
    test_files: [cmd/alpha_test.go]
  - slug: beta
    title: Beta thing
    blocked_by: [alpha]
    window: 40000
    entry_symbols: [runBeta]
    test_files: [cmd/beta_test.go]
`

// badPath sits in a `### Details` block: names in What to build and Acceptance
// criteria count as planned, and a re-run of draft keeps this block.
const badPath = "### Details\n\nSee `docs/nowhere.md`.\n\n## Where to look"

// submitSetup drafts submitPlan.
func submitSetup(t *testing.T) (d Deps, plan, manifest string) {
	t.Helper()
	d, plan, manifest = draftSetup(t, submitPlan)
	d.CommandTree = func() *cobra.Command { return &cobra.Command{Use: "gx"} }
	runDraftCmd(t, d, plan, manifest)
	return d, plan, manifest
}

func submitOut(t *testing.T, d Deps, manifest, slug string) (out, errOut string, err error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	d.Env.Stdout, d.Env.Stderr = &stdout, &stderr
	err = execute(t, []string{"tickets", "draft", "submit", "mine:demo-impl", slug, "--manifest", manifest}, d)
	return stdout.String(), stderr.String(), err
}

// editBody replaces old with new in the body of slug.
func editBody(t *testing.T, manifest, slug, old, new string) {
	t.Helper()
	path := filepath.Join(filepath.Dir(manifest), "draft-body-"+slug+".md")
	body := readFile(t, path)
	if !strings.Contains(body, old) {
		t.Fatalf("%s body lacks %q:\n%s", slug, old, body)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(body, old, new, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fillBody writes both parts the skeleton of slug leaves open.
func fillBody(t *testing.T, manifest, slug string) {
	t.Helper()
	editBody(t, manifest, slug, "<!-- TODO -->", "Build the thing.")
	editBody(t, manifest, slug, "<!-- TODO -->", "- [ ] The thing works.")
}

func progressPath(manifest string) string {
	return strings.TrimSuffix(manifest, ".yaml") + ".progress.json"
}

func progressRow(t *testing.T, manifest, slug string) map[string]any {
	t.Helper()
	var p struct{ Tickets []map[string]any }
	if err := json.Unmarshal([]byte(readFile(t, progressPath(manifest))), &p); err != nil {
		t.Fatal(err)
	}
	for _, row := range p.Tickets {
		if row["slug"] == slug {
			return row
		}
	}
	t.Fatalf("no progress row for %s", slug)
	return nil
}

func requireState(t *testing.T, manifest, slug, want string) {
	t.Helper()
	if got := progressRow(t, manifest, slug)["state"]; got != want {
		t.Errorf("%s state = %v, want %s", slug, got, want)
	}
}

func requireExit1(t *testing.T, err error, out string) {
	t.Helper()
	var exit *cmdbase.ExitError
	if !errors.As(err, &exit) || exit.Code != 1 {
		t.Fatalf("err = %v, want exit 1\n%s", err, out)
	}
}

func TestDraftSubmit_RefusesWithEveryProblemThenAccepts(t *testing.T) {
	d, _, manifest := submitSetup(t)
	editBody(t, manifest, "alpha", "<!-- TODO -->", "Build the alpha.")
	editBody(t, manifest, "alpha", "<!-- TODO -->", "")
	editBody(t, manifest, "alpha", "## Where to look", badPath)

	out, _, err := submitOut(t, d, manifest, "alpha")
	requireExit1(t, err, out)
	for _, want := range []string{"alpha: refused, 2 problem(s)", "## Acceptance criteria is empty", "docs/nowhere.md"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	requireState(t, manifest, "alpha", "refused")

	editBody(t, manifest, "alpha", "## Acceptance criteria\n", "## Acceptance criteria\n\n- [ ] The alpha works.\n")
	editBody(t, manifest, "alpha", "docs/nowhere.md", "cmd/sym.go")
	out, _, err = submitOut(t, d, manifest, "alpha")
	if err != nil {
		t.Fatalf("submit after the fix: %v\n%s", err, out)
	}
	if !strings.Contains(out, "alpha: written") {
		t.Errorf("output:\n%s", out)
	}
	requireState(t, manifest, "alpha", "written")

	progress, err := ticketspec.ReadProgress(manifest)
	if err != nil {
		t.Fatal(err)
	}
	row := progress.Ticket("alpha")
	if len(row.Problems) != 0 {
		t.Errorf("Problems = %v, want none once written", row.Problems)
	}
	if got := strings.Join(row.LastProblems, "\n"); !strings.Contains(got, "## Acceptance criteria is empty") || !strings.Contains(got, "docs/nowhere.md") {
		t.Errorf("LastProblems = %q, want the refusal text kept", got)
	}
}

func TestDraftSubmitAndPublish_RefuseBannedCommands(t *testing.T) {
	for name, tc := range map[string]struct{ command, rule string }{
		"pnpm exec":      {"pnpm exec vitest", "npx, bunx, pnpm dlx or pnpm exec"},
		"cd then runner": {"cd webui && pnpm exec playwright test", "cd before a runner"},
	} {
		t.Run(name, func(t *testing.T) {
			d, _, manifest := submitSetup(t)
			fillBody(t, manifest, "alpha")
			fillBody(t, manifest, "beta")
			editBody(t, manifest, "alpha", "Build the thing.", "Run: "+tc.command)

			out, _, err := submitOut(t, d, manifest, "alpha")
			requireExit1(t, err, out)
			if !strings.Contains(out, tc.command+": banned command") || !strings.Contains(out, tc.rule) {
				t.Errorf("submit output lacks the %q rule:\n%s", tc.rule, out)
			}

			// With the progress file, publish stops at the hand-in gate instead.
			if err := os.Remove(progressPath(manifest)); err != nil {
				t.Fatal(err)
			}
			var buf bytes.Buffer
			d.Env.Stdout, d.Env.Stderr = &buf, &buf
			err = execute(t, []string{"tickets", "publish", "mine:e", "--manifest", manifest, "--dry-run"}, d)
			if err == nil || !strings.Contains(err.Error()+buf.String(), tc.rule) {
				t.Errorf("publish err = %v, want the %q rule:\n%s", err, tc.rule, buf.String())
			}
		})
	}
}

func TestDraftSubmit_PrintsInvalidSizeLimitsAsSkipped(t *testing.T) {
	d, _, manifest := submitSetup(t)
	fillBody(t, manifest, "alpha")
	cwd, err := d.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cwd, ".gx"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cwd, ".gx", "config.json"), []byte(`{"size-limits":{"max":1}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	out, _, err := submitOut(t, d, manifest, "alpha")
	if err != nil {
		t.Fatalf("submit: %v\n%s", err, out)
	}
	if !strings.Contains(out, "skipped: size limits: ") || !strings.Contains(out, `unknown field "max"`) {
		t.Errorf("output lacks the skipped line:\n%s", out)
	}
}

func TestDraftSubmit_NoServerIsSilent(t *testing.T) {
	d, _, manifest := submitSetup(t)
	fillBody(t, manifest, "alpha")

	out, errOut, err := submitOut(t, d, manifest, "alpha")
	if err != nil {
		t.Fatalf("submit: %v\n%s", err, out)
	}
	if errOut != "" {
		t.Errorf("stderr = %q, want nothing", errOut)
	}
	requireState(t, manifest, "alpha", "written")
	requireState(t, manifest, "beta", "waiting")
}

func TestDraftSubmit_ConcurrentRunsBothCount(t *testing.T) {
	d, _, manifest := submitSetup(t)
	slugs := []string{"alpha", "beta"}
	for _, slug := range slugs {
		fillBody(t, manifest, slug)
	}

	var wg sync.WaitGroup
	for _, slug := range slugs {
		wg.Go(func() {
			if out, _, err := submitOut(t, d, manifest, slug); err != nil {
				t.Errorf("submit %s: %v\n%s", slug, err, out)
			}
		})
	}
	wg.Wait()
	for _, slug := range slugs {
		requireState(t, manifest, slug, "written")
	}
}

func TestDraftSubmit_RerunOfDraftRechecksAndKeepsRows(t *testing.T) {
	d, plan, manifest := submitSetup(t)
	fillBody(t, manifest, "alpha")
	if out, _, err := submitOut(t, d, manifest, "alpha"); err != nil {
		t.Fatalf("submit: %v\n%s", err, out)
	}
	path := progressPath(manifest)
	marked := strings.Replace(readFile(t, path), `"slug": "alpha",`, `"slug": "alpha", "note": "keep me",`, 1)
	if err := os.WriteFile(path, []byte(marked), 0o644); err != nil {
		t.Fatal(err)
	}
	editBody(t, manifest, "alpha", "## Where to look", badPath)

	out, err := draftOut(t, d, plan, manifest)
	requireExit1(t, err, out)
	if !strings.Contains(out, "alpha: refused") || !strings.Contains(out, "docs/nowhere.md") {
		t.Errorf("output:\n%s", out)
	}
	requireState(t, manifest, "alpha", "refused")
	requireState(t, manifest, "beta", "waiting")
	if got := progressRow(t, manifest, "alpha")["note"]; got != "keep me" {
		t.Errorf("unknown field = %v, want it kept", got)
	}
}

func TestDraftSubmit_CountsRefusalsOnlyWhereTheFileHasTheCount(t *testing.T) {
	// refusals is the progress file's count, nil when the file has none.
	refusals := func(t *testing.T, manifest string) *int {
		t.Helper()
		var p struct{ Refusals *int }
		if err := json.Unmarshal([]byte(readFile(t, progressPath(manifest))), &p); err != nil {
			t.Fatal(err)
		}
		return p.Refusals
	}
	refuseTwiceThenAccept := func(t *testing.T, d Deps, manifest string) {
		t.Helper()
		fillBody(t, manifest, "alpha")
		editBody(t, manifest, "alpha", "## Where to look", badPath)
		for range 2 {
			out, _, err := submitOut(t, d, manifest, "alpha")
			requireExit1(t, err, out)
		}
		editBody(t, manifest, "alpha", "docs/nowhere.md", "cmd/sym.go")
		if out, _, err := submitOut(t, d, manifest, "alpha"); err != nil {
			t.Fatalf("submit after the fix: %v\n%s", err, out)
		}
	}

	t.Run("a new file counts them", func(t *testing.T) {
		d, _, manifest := submitSetup(t)
		refuseTwiceThenAccept(t, d, manifest)
		if got := refusals(t, manifest); got == nil {
			t.Error("refusals is absent, want 2")
		} else if *got != 2 {
			t.Errorf("refusals = %d, want 2", *got)
		}
	})
	t.Run("a file without the count stays without it", func(t *testing.T) {
		d, plan, manifest := submitSetup(t)
		path := progressPath(manifest)
		var old map[string]any
		if err := json.Unmarshal([]byte(readFile(t, path)), &old); err != nil {
			t.Fatal(err)
		}
		delete(old, "refusals")
		raw, err := json.Marshal(old)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		refuseTwiceThenAccept(t, d, manifest)
		runDraftCmd(t, d, plan, manifest)
		if got := refusals(t, manifest); got != nil {
			t.Errorf("refusals = %d, want none", *got)
		}
	})
}

// The finished Main agent's elapsed time ends at the last hand-in.
func TestDraftSubmit_HandInTimeSurvivesASecondDraftRun(t *testing.T) {
	d, plan, manifest := submitSetup(t)
	handedInAt := func() string {
		t.Helper()
		var p struct {
			Tickets []struct {
				Slug       string `json:"slug"`
				HandedInAt string `json:"handed_in_at"`
			} `json:"tickets"`
		}
		if err := json.Unmarshal([]byte(readFile(t, progressPath(manifest))), &p); err != nil {
			t.Fatal(err)
		}
		for _, row := range p.Tickets {
			if row.Slug == "alpha" {
				return row.HandedInAt
			}
		}
		t.Fatal("no row for alpha")
		return ""
	}

	fillBody(t, manifest, "alpha")
	if out, _, err := submitOut(t, d, manifest, "alpha"); err != nil {
		t.Fatalf("submit: %v\n%s", err, out)
	}
	first := handedInAt()
	if _, err := time.Parse(time.RFC3339, first); err != nil {
		t.Fatalf("handed_in_at = %q, want the time of the submit", first)
	}
	// An old value, so that a restamp within the same instant cannot pass.
	const old = "2020-01-02T03:04:05Z"
	path := progressPath(manifest)
	if err := os.WriteFile(path, []byte(strings.Replace(readFile(t, path), first, old, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	runDraftCmd(t, d, plan, manifest)

	if got := handedInAt(); got != old {
		t.Errorf("handed_in_at = %q, want %q", got, old)
	}
}

// The Main agent's elapsed time counts from the first draft run.
func TestDraft_StartTimeSurvivesSubmitAndASecondRun(t *testing.T) {
	d, plan, manifest := submitSetup(t)
	startedAt := func() string {
		t.Helper()
		var p struct {
			StartedAt string `json:"started_at"`
		}
		if err := json.Unmarshal([]byte(readFile(t, progressPath(manifest))), &p); err != nil {
			t.Fatal(err)
		}
		return p.StartedAt
	}
	first := startedAt()
	if _, err := time.Parse(time.RFC3339, first); err != nil {
		t.Fatalf("started_at = %q, want the time of the first draft run", first)
	}
	// An old value, so that a rewrite within the same instant cannot pass.
	const old = "2020-01-02T03:04:05Z"
	path := progressPath(manifest)
	if err := os.WriteFile(path, []byte(strings.Replace(readFile(t, path), first, old, 1)), 0o644); err != nil {
		t.Fatal(err)
	}

	fillBody(t, manifest, "alpha")
	if out, _, err := submitOut(t, d, manifest, "alpha"); err != nil {
		t.Fatalf("submit: %v\n%s", err, out)
	}
	runDraftCmd(t, d, plan, manifest)

	if got := startedAt(); got != old {
		t.Errorf("started_at = %q, want %q", got, old)
	}
}

// A Design's map has tickets of its own under the same IDs, so reading the map
// instead of the -impl epic leaves the name unplanned.
func TestDraftSubmit_MapAddressChecksTheImplEpicTickets(t *testing.T) {
	plan := strings.Replace(submitPlan, "title: Alpha thing\n", "title: Alpha thing\n    blocked_by: [\"01\"]\n", 1)
	for _, tc := range []struct {
		name, addr, first string
		planned           bool
	}{
		{name: "design", addr: "mine:demo", first: "demo-impl"},
		{name: "first slice", addr: "mine:demo-impl", first: "demo-impl"},
		{name: "later slice", addr: "mine:demo-part-2", first: "demo-impl"},
		{name: "planned split", addr: "mine:demo", first: "demo-impl-1", planned: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			addr := tc.addr
			d, planPath, _ := draftSetup(t, plan)
			drafts := designMap(t, d)
			d.CommandTree = func() *cobra.Command { return &cobra.Command{Use: "gx"} }
			projectDir := filepath.Dir(filepath.Dir(drafts))
			twoSlices := "---\nkind: map\nstatus: open\nslices:\n  - epic: demo-impl\n    branch: demo-impl\n  - epic: demo-part-2\n    branch: demo-part-2\n---\n\n# demo\n"
			if tc.planned {
				twoSlices = "---\nkind: map\nstatus: open\n---\n\n# demo\n"
			}
			if err := os.WriteFile(filepath.Join(projectDir, "demo", "ticket.md"), []byte(twoSlices), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(projectDir, "demo-part-2"), 0o755); err != nil {
				t.Fatal(err)
			}
			for epic, build := range map[string]string{
				"demo":   "Decide the thing.",
				tc.first: "This adds `docs/nowhere.md`.",
			} {
				issues := filepath.Join(projectDir, epic, "issues")
				if err := os.MkdirAll(issues, 0o755); err != nil {
					t.Fatal(err)
				}
				ticket := "---\nid: \"01\"\nstatus: open\ntype: implement\n---\n\n# Seed\n\n## What to build\n\n" + build + "\n"
				if err := os.WriteFile(filepath.Join(issues, "01-seed.md"), []byte(ticket), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if err := execute(t, []string{"tickets", "draft", addr, "--plan", planPath}, d); err != nil {
				t.Fatalf("draft: %v", err)
			}
			manifest := filepath.Join(drafts, "manifest.yaml")
			if tc.planned {
				body, err := os.ReadFile(manifest)
				if err != nil {
					t.Fatal(err)
				}
				// draft records the unsplit name; plan the split in its place.
				planned := strings.Replace(string(body), "epic: demo-impl\n", "epic: demo-impl-1\n", 1)
				if planned == string(body) {
					t.Fatalf("manifest records no demo-impl Slice:\n%s", body)
				}
				if err := os.WriteFile(manifest, []byte(planned), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			editBody(t, manifest, "alpha", "## Where to look", badPath)
			fillBody(t, manifest, "alpha")

			var out bytes.Buffer
			d.Env.Stdout = &out
			if err := execute(t, []string{"tickets", "draft", "submit", addr, "alpha"}, d); err != nil {
				t.Fatalf("submit: %v\n%s", err, out.String())
			}
			requireState(t, manifest, "alpha", "written")
			if tc.planned {
				return // a second draft of this unsplit plan would undo the hand-made split
			}

			if err := execute(t, []string{"tickets", "draft", "mine:demo", "--plan", planPath}, d); err != nil {
				t.Fatalf("second draft: %v\n%s", err, out.String())
			}
			requireState(t, manifest, "alpha", "written")
		})
	}
}

func TestDraftSubmit_RequiresStylingFacts(t *testing.T) {
	const part = "### Styling facts\n\n<!-- TODO -->"
	plan := strings.Replace(submitPlan, "title: Alpha thing\n",
		"title: Alpha thing\n    mock_states: [\"$(gx tickets root)/demo/mocks/01.html, calm, 1100px, parts: top-bar\"]\n", 1)
	d, planPath, manifest := draftSetup(t, plan)
	d.CommandTree = func() *cobra.Command { return &cobra.Command{Use: "gx"} }
	runDraftCmd(t, d, planPath, manifest)
	editBody(t, manifest, "alpha", "<!-- TODO -->", "Build the alpha.")
	editBody(t, manifest, "alpha", "## Acceptance criteria\n\n<!-- TODO -->", "## Acceptance criteria\n\n- [ ] The alpha works.")

	refused := func(name, want string) {
		t.Helper()
		out, _, err := submitOut(t, d, manifest, "alpha")
		requireExit1(t, err, out)
		for _, w := range []string{"alpha: refused, 1 problem(s)", want} {
			if !strings.Contains(out, w) {
				t.Errorf("%s: output lacks %q:\n%s", name, w, out)
			}
		}
	}
	refused("marked", "<!-- TODO --> marker")
	editBody(t, manifest, "alpha", part, "### Styling facts\n")
	refused("emptied", "## Mock check: ### Styling facts is missing or empty")
	editBody(t, manifest, "alpha", "### Styling facts\n", "")
	refused("deleted", "## Mock check: ### Styling facts is missing or empty")

	editBody(t, manifest, "alpha", "## Acceptance criteria", "### Styling facts\n\n- top-bar: grey\n\n## Acceptance criteria")
	if out, _, err := submitOut(t, d, manifest, "alpha"); err != nil {
		t.Fatalf("submit: %v\n%s", err, out)
	}
	requireState(t, manifest, "alpha", "written")
}

const writerFile = `## What to build

Build the alpha.

## Test seams

### Details

- Seam 1: the alpha command.

## Where to look

### Details

- Start at ` + "`cmd/sym.go`" + `.

## Acceptance criteria

- [ ] The alpha works.
`

func writeParts(t *testing.T, manifest, slug, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(filepath.Dir(manifest), "draft-parts-"+slug+".md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func draftBody(t *testing.T, manifest, slug string) string {
	t.Helper()
	return readFile(t, filepath.Join(filepath.Dir(manifest), "draft-body-"+slug+".md"))
}

func requireContains(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("lacks %q:\n%s", want, text)
		}
	}
}

// writerFileNaming is writerFile with lines added under Where to look, where
// claim lint checks every name.
func writerFileNaming(lines string) string {
	return strings.Replace(writerFile, "- Start at `cmd/sym.go`.", lines, 1)
}

func TestDraftSubmit_ExpandsShortSkillPaths(t *testing.T) {
	d, plan, manifest := submitSetup(t)
	writeRepoFiles(t, d, map[string]string{
		"skills/gx-design/spec.md": "# Spec\n",
		"skills/gx-design/run.go":  "package design\n\nfunc Run() {}\n",
		"skills/gx-root/a.md":      "# A\n",
		"gx-root/a.md":             "# A\n",
		"skills/gx-web/b.md":       "# B\n",
		"webui/gx-web/b.md":        "# B\n",
	})
	fence := "```sh\ncat `gx-design/spec.md`\nSpec: gx-design/spec.md\n```"
	writeParts(t, manifest, "alpha", writerFileNaming(
		"- Read `gx-design/spec.md` and `gx-design/run.go:Run`.\n- Keep `gx-root/a.md` and `gx-web/b.md`.\n\nSpec: gx-design/spec.md\n\n"+fence))

	out, _, err := submitOut(t, d, manifest, "alpha")
	if err != nil {
		t.Fatalf("submit: %v\n%s", err, out)
	}
	requireContains(t, out, "alpha: written",
		"rewrote gx-design/spec.md to skills/gx-design/spec.md\n",
		"rewrote gx-design/run.go to skills/gx-design/run.go\n")
	if got := strings.Count(out, "rewrote "); got != 2 {
		t.Errorf("rewrite lines = %d, want 2:\n%s", got, out)
	}
	body := draftBody(t, manifest, "alpha")
	requireContains(t, body,
		"- Read `skills/gx-design/spec.md` and `skills/gx-design/run.go:Run`.",
		"- Keep `gx-root/a.md` and `gx-web/b.md`.",
		"\nSpec: skills/gx-design/spec.md\n", fence)

	runDraftCmd(t, d, plan, manifest)
	if got := draftBody(t, manifest, "alpha"); got != body {
		t.Errorf("draft changed the body:\n%s\nwas:\n%s", got, body)
	}
	requireState(t, manifest, "alpha", "written")

	// A path that exists under neither place stays a miss.
	writeParts(t, manifest, "beta", writerFileNaming("- Read `gx-design/nope.md`."))
	out, _, err = submitOut(t, d, manifest, "beta")
	requireExit1(t, err, out)
	requireContains(t, out, "gx-design/nope.md: no such file")
	requireContains(t, draftBody(t, manifest, "beta"), "`gx-design/nope.md`")
}

func TestDraftSubmit_MergesTheWriterFile(t *testing.T) {
	d, plan, manifest := submitSetup(t)
	writeParts(t, manifest, "alpha", writerFile)
	writeParts(t, manifest, "beta", writerFile)
	for _, slug := range []string{"alpha", "beta"} {
		out, _, err := submitOut(t, d, manifest, slug)
		if err != nil {
			t.Fatalf("submit %s: %v\n%s", slug, err, out)
		}
		requireContains(t, out, slug+": written")
	}
	body := draftBody(t, manifest, "alpha")
	requireContains(t, body, "# Alpha thing", "`cmd/alpha_test.go`", "`runAlpha`",
		"Build the alpha.", "- Seam 1: the alpha command.", "- Start at `cmd/sym.go`.", "- [ ] The alpha works.")
	if err := execute(t, []string{"tickets", "publish", "mine:e", "--manifest", manifest, "--dry-run"}, d); err != nil {
		t.Errorf("publish --dry-run: %v", err)
	}

	runDraftCmd(t, d, plan, manifest)
	if got := draftBody(t, manifest, "alpha"); got != body {
		t.Errorf("draft changed the body:\n%s\nwas:\n%s", got, body)
	}
}

func TestDraftSubmit_ChecksTheMergedBodyAndWritesItWhenRefused(t *testing.T) {
	d, _, manifest := submitSetup(t)
	writeParts(t, manifest, "alpha", "## What to build\n\nBuild it.\n\n## Test seams\n\n### Details\n\nSee `docs/nowhere.md`.\n")

	out, _, err := submitOut(t, d, manifest, "alpha")
	requireExit1(t, err, out)
	requireContains(t, out, "alpha: refused, 2 problem(s)", "docs/nowhere.md", "marker")
	requireContains(t, draftBody(t, manifest, "alpha"), "Build it.", "docs/nowhere.md")
	requireState(t, manifest, "alpha", "refused")
}

func TestDraftSubmit_TheWriterFileIsTheOnlySourceOfTheParts(t *testing.T) {
	d, plan, manifest := draftSetup(t, "tickets:\n  - slug: alpha\n    title: Alpha thing\n    window: 40000\n")
	d.CommandTree = func() *cobra.Command { return &cobra.Command{Use: "gx"} }
	runDraftCmd(t, d, plan, manifest)
	writeParts(t, manifest, "alpha", writerFile)
	if out, _, err := submitOut(t, d, manifest, "alpha"); err != nil {
		t.Fatalf("submit: %v\n%s", err, out)
	}
	if body := draftBody(t, manifest, "alpha"); strings.Contains(body, "none —") {
		t.Errorf("body has a none line beside its details:\n%s", body)
	}

	writeParts(t, manifest, "alpha", "## What to build\n\nBuild less.\n\n## Acceptance criteria\n\n- [ ] Less works.\n")
	if out, _, err := submitOut(t, d, manifest, "alpha"); err != nil {
		t.Fatalf("second submit: %v\n%s", err, out)
	}
	body := draftBody(t, manifest, "alpha")
	requireContains(t, body, "Build less.", "none — the plan names no test files.", "none — the plan names no entry symbols.")
	for _, gone := range []string{"Build the alpha.", "### Details"} {
		if strings.Contains(body, gone) {
			t.Errorf("body keeps %q:\n%s", gone, body)
		}
	}
}

func TestDraftSubmit_RefusesTextThatWouldBeDropped(t *testing.T) {
	for name, tc := range map[string]struct{ old, new, want string }{
		"another heading":     {"## Acceptance criteria", "## Notes\n\nA note.\n\n## Acceptance criteria", "`## Notes`"},
		"a second heading":    {"## Test seams", "## What to build\n\nMore.\n\n## Test seams", "second `## What to build`"},
		"before any heading":  {"## What to build", "# My title\n\n## What to build", "`# My title`"},
		"outside the details": {"## Where to look\n", "## Where to look\n\n- A stray line.\n", "`- A stray line.`"},
		"styling facts":       {"## Acceptance criteria", "## Mock check\n\n### Styling facts\n\n- grey\n\n## Acceptance criteria", "no mock states"},
	} {
		t.Run(name, func(t *testing.T) {
			d, plan, manifest := submitSetup(t)
			writeParts(t, manifest, "alpha", strings.Replace(writerFile, tc.old, tc.new, 1))

			out, _, err := submitOut(t, d, manifest, "alpha")
			requireExit1(t, err, out)
			requireContains(t, out, tc.want)

			// The re-check of draft must not accept what submit refused.
			out, err = draftOut(t, d, plan, manifest)
			requireExit1(t, err, out)
			requireState(t, manifest, "alpha", "refused")
		})
	}
}

func TestDraftSubmit_AcceptsSectionWithoutDetailsHeading(t *testing.T) {
	d, _, manifest := submitSetup(t)
	loose := strings.NewReplacer("### Details\n\n", "").Replace(writerFile)
	writeParts(t, manifest, "alpha", loose)

	out, _, err := submitOut(t, d, manifest, "alpha")
	if err != nil {
		t.Fatalf("submit: %v\n%s", err, out)
	}
	requireContains(t, out, "written")
	requireContains(t, draftBody(t, manifest, "alpha"), "### Details\n\n- Seam 1: the alpha command.", "### Details\n\n- Start at `cmd/sym.go`.")
}

func TestDraftSubmit_NamesTheWriterFileItExpected(t *testing.T) {
	d, _, manifest := submitSetup(t)

	out, _, err := submitOut(t, d, manifest, "alpha")
	requireExit1(t, err, out)
	requireContains(t, out, filepath.Join(filepath.Dir(manifest), "draft-parts-alpha.md"))
}

func TestDraftSubmit_WithoutRenderDataChangesNothing(t *testing.T) {
	d, _, manifest := submitSetup(t)
	writeParts(t, manifest, "alpha", writerFile)
	if err := os.Remove(strings.TrimSuffix(manifest, ".yaml") + ".render.json"); err != nil {
		t.Fatal(err)
	}
	body, progress := draftBody(t, manifest, "alpha"), readFile(t, progressPath(manifest))

	_, _, err := submitOut(t, d, manifest, "alpha")
	if err == nil || !strings.Contains(err.Error(), "run `gx tickets draft` again") {
		t.Fatalf("err = %v", err)
	}
	if draftBody(t, manifest, "alpha") != body || readFile(t, progressPath(manifest)) != progress {
		t.Error("submit changed the body or the progress file")
	}
}

func TestTicketsDraft_KeepsWriterFilesAndDeletesThoseOfDroppedSlugs(t *testing.T) {
	d, plan, manifest := submitSetup(t)
	writeParts(t, manifest, "alpha", writerFile)
	writeParts(t, manifest, "beta", writerFile)
	onlyAlpha, _, _ := strings.Cut(submitPlan, "  - slug: beta")
	if err := os.WriteFile(plan, []byte(onlyAlpha), 0o644); err != nil {
		t.Fatal(err)
	}

	runDraftCmd(t, d, plan, manifest)
	requireContains(t, draftBody(t, manifest, "alpha"), "Build the alpha.")
	if _, err := os.Stat(filepath.Join(filepath.Dir(manifest), "draft-parts-beta.md")); !os.IsNotExist(err) {
		t.Errorf("beta's writer file is still there: %v", err)
	}
}

func TestDraftSubmit_WarnsOfAWriteToAnArchivedEpic(t *testing.T) {
	d, _, manifest := submitSetup(t)
	fillBody(t, manifest, "beta")
	editBody(t, manifest, "beta", "Build the thing.", "Update the text in `old-epic`.")
	cwd, _ := d.Env.Getwd()
	project, err := tickets.RootForDirs(d.Dirs(), cwd)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(project, ".archive", "old-epic"), 0o755); err != nil {
		t.Fatal(err)
	}

	out, _, err := submitOut(t, d, manifest, "beta")
	if err != nil {
		t.Fatalf("submit: %v\n%s", err, out)
	}
	if !strings.Contains(out, "old-epic is in an archived epic and read-only") {
		t.Errorf("output:\n%s", out)
	}
}

func TestDraftSubmit_UnwrittenBlockerMakesAMissAWarning(t *testing.T) {
	d, _, manifest := submitSetup(t)
	fillBody(t, manifest, "beta")
	editBody(t, manifest, "beta", "## Where to look", badPath)

	out, _, err := submitOut(t, d, manifest, "beta")
	if err != nil {
		t.Fatalf("submit: %v\n%s", err, out)
	}
	if !strings.Contains(out, "warning: ") || !strings.Contains(out, "docs/nowhere.md") {
		t.Errorf("output:\n%s", out)
	}
	requireState(t, manifest, "beta", "written")
}
