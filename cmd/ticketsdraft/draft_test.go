package ticketsdraft

import (
	"bytes"
	"fmt"
	"github.com/elentok/gx/tickets/ticketspec"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/migrations"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

const draftPlan = `scenario: demo
tickets:
  - slug: alpha
    title: Alpha thing
    window: 40000
    entry_symbols: [runAlpha]
    test_files: [cmd/alpha_test.go]
    mock_states: ["$(gx tickets root)/demo/mocks/01.html, calm, 1100px, parts: top-bar"]
    changed_symbols: [AlphaFn]
    changed_fields: [Alpha.Field]
  - slug: beta
    title: Beta thing
    blocked_by: [alpha]
    window: 40000
    entry_symbols: [runBeta]
    test_files: [cmd/beta_test.go]
    mock_states: ["$(gx tickets root)/demo/mocks/01.html, busy, 1100px, parts: tray"]
  - slug: gamma
    title: Gamma thing
    window: 40000
    entry_symbols: [runGamma]
    test_files: [cmd/gamma_test.go]
    mock_states: ["$(gx tickets root)/demo/mocks/02.html, calm, 800px, parts: list"]
`

// draftFixture puts the files and symbols that draftPlan names into the repo.
func draftFixture(t *testing.T, d Deps) {
	t.Helper()
	cwd, _ := d.Getwd()
	if err := os.MkdirAll(filepath.Join(cwd, "cmd"), 0o755); err != nil {
		t.Fatal(err)
	}
	src := "package cmd\n\nfunc runAlpha() {}\nfunc runBeta() {}\nfunc runGamma() {}\nfunc AlphaFn() {}\n\nfunc callerOfAlpha() { runAlpha() }\n"
	files := map[string]string{"sym.go": src}
	for _, n := range []string{"alpha", "beta", "gamma"} {
		files[n+"_test.go"] = "package cmd\n\nimport \"testing\"\n\nfunc Test" + strings.ToUpper(n[:1]) + n[1:] + "(t *testing.T) {}\n"
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(cwd, "cmd", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	projectDir, _, _, err := tickets.ResolveEpicTarget(d.Dirs(), cwd, "mine:demo-impl")
	if err != nil {
		t.Fatal(err)
	}
	mocks := filepath.Join(projectDir, "demo", "mocks")
	testutil.WriteFile(t, mocks, "01.html", `<div data-mock-state="calm"><p data-mock-part="top-bar"></p></div><div data-mock-state="busy"><p data-mock-part="tray"></p></div>`)
	testutil.WriteFile(t, mocks, "02.html", `<div data-mock-state="calm"><p data-mock-part="list"></p></div>`)
}

// onlyTools sets PATH to a directory holding just the named tools, plus a
// fake gopls when fakeGopls is set.
func onlyTools(t *testing.T, fakeGopls bool, tools ...string) {
	t.Helper()
	dir := t.TempDir()
	for _, tool := range tools {
		p, err := exec.LookPath(tool)
		if err != nil {
			t.Skipf("%s not on PATH", tool)
		}
		if err := os.Symlink(p, filepath.Join(dir, tool)); err != nil {
			t.Fatal(err)
		}
	}
	if fakeGopls {
		fakeServer(t, filepath.Join(dir, "gopls"), "ok", "cmd/sym.go:8")
	}
	t.Setenv("PATH", dir)
}

func draftSetup(t *testing.T, plan string) (d Deps, planPath, manifest string) {
	t.Helper()
	d = setupProject(t)
	draftFixture(t, d)
	onlyTools(t, false, "rg", "git") // never a real gopls: it takes seconds per run
	dir := t.TempDir()
	planPath = filepath.Join(dir, "plan.yaml")
	if err := os.WriteFile(planPath, []byte(plan), 0o644); err != nil {
		t.Fatal(err)
	}
	return d, planPath, filepath.Join(dir, "draft.yaml")
}

// mustDraft runs the draft command and returns its output.
func mustDraft(t *testing.T, d Deps, plan, manifest string) string {
	t.Helper()
	out, err := draftOut(t, d, plan, manifest)
	if err != nil {
		t.Fatalf("draft: %v\n%s", err, out)
	}
	return out
}

func runDraftCmd(t *testing.T, d Deps, plan, manifest string) {
	t.Helper()
	if err := execute(t, []string{"tickets", "draft", "mine:demo-impl", "--plan", plan, "--manifest", manifest}, d); err != nil {
		t.Fatalf("draft: %v", err)
	}
}

func TestTicketsDraft_WritesManifestAndBodies(t *testing.T) {
	d, plan, manifest := draftSetup(t, draftPlan)
	runDraftCmd(t, d, plan, manifest)
	m := readFile(t, manifest)
	for _, want := range []string{"slug: alpha\n", "slug: beta\n", "slug: gamma\n", "body: draft-body-beta.md", "- alpha"} {
		if !strings.Contains(m, want) {
			t.Errorf("manifest lacks %q:\n%s", want, m)
		}
	}
	for _, slug := range []string{"alpha", "beta", "gamma"} {
		body := readFile(t, filepath.Join(filepath.Dir(manifest), "draft-body-"+slug+".md"))
		for _, want := range []string{"# " + strings.ToUpper(slug[:1]) + slug[1:] + " thing", "## Test seams", "## Where to look", "## Mock check", "Fixture scenario: demo", "cmd/" + slug + "_test.go", "run" + strings.ToUpper(slug[:1]) + slug[1:]} {
			if !strings.Contains(body, want) {
				t.Errorf("%s body lacks %q:\n%s", slug, want, body)
			}
		}
		if n := strings.Count(body, "<!-- TODO -->"); n != 3 {
			t.Errorf("%s body has %d markers, want 3", slug, n)
		}
		if want := "\n### Styling facts\n\n<!-- TODO -->\n\n## Acceptance criteria\n"; !strings.Contains(body, want) {
			t.Errorf("%s body lacks %q:\n%s", slug, want, body)
		}
	}
}

func TestTicketsDraft_MissingMockFileIsAMiss(t *testing.T) {
	bad := strings.NewReplacer("02.html", "03.html", "busy", "gone").Replace(draftPlan)
	d, plan, manifest := draftSetup(t, bad)
	out, err := draftOut(t, d, plan, manifest)
	requireExit1(t, err, out)
	for _, want := range []*regexp.Regexp{
		regexp.MustCompile(`(?m)^miss: gamma: ## Mock check names a missing mock \S+/demo/mocks/03\.html \(`),
		regexp.MustCompile(`(?m)^miss: beta: ## Mock check names a state gone `),
	} {
		if !want.MatchString(out) {
			t.Errorf("output does not match %q:\n%s", want, out)
		}
	}
	readFile(t, filepath.Join(filepath.Dir(manifest), "draft-body-gamma.md")) // still written
}

func TestTicketsDraft_NoMockStatesNoStylingFacts(t *testing.T) {
	d, plan, manifest := draftSetup(t, submitPlan)
	runDraftCmd(t, d, plan, manifest)
	body := readFile(t, filepath.Join(filepath.Dir(manifest), "draft-body-alpha.md"))
	for _, banned := range []string{"## Mock check", "### Styling facts"} {
		if strings.Contains(body, banned) {
			t.Errorf("body without mock_states has %q:\n%s", banned, body)
		}
	}
}

func TestTicketsDraft_RerunKeepsStylingFacts(t *testing.T) {
	d, plan, manifest := draftSetup(t, draftPlan)
	runDraftCmd(t, d, plan, manifest)
	alpha := filepath.Join(filepath.Dir(manifest), "draft-body-alpha.md")
	editBody(t, manifest, "alpha", "### Styling facts\n\n<!-- TODO -->", "### Styling facts\n\n- top-bar: grey")
	rerun := func(old, new string) string {
		t.Helper()
		if err := os.WriteFile(plan, []byte(strings.Replace(draftPlan, old, new, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		runDraftCmd(t, d, plan, manifest)
		return readFile(t, alpha)
	}

	got := rerun("calm, 1100px", "calm, 900px")
	for _, want := range []string{"calm, 900px, parts: top-bar\n", "### Styling facts\n\n- top-bar: grey\n\n## Acceptance criteria"} {
		if !strings.Contains(got, want) {
			t.Errorf("alpha lacks %q after re-run:\n%s", want, got)
		}
	}

	got = rerun(`    mock_states: ["$(gx tickets root)/demo/mocks/01.html, calm, 1100px, parts: top-bar"]`+"\n", "")
	for _, banned := range []string{"## Mock check", "top-bar: grey"} {
		if strings.Contains(got, banned) {
			t.Errorf("alpha without mock_states keeps %q:\n%s", banned, got)
		}
	}
}

func TestTicketsDraft_RerunKeepsAgentTextAndDeletesRemovedSlug(t *testing.T) {
	d, plan, manifest := draftSetup(t, draftPlan)
	runDraftCmd(t, d, plan, manifest)
	dir := filepath.Dir(manifest)
	alpha := filepath.Join(dir, "draft-body-alpha.md")
	edited := strings.Replace(readFile(t, alpha), "<!-- TODO -->", "Build the alpha.", 1)
	if err := os.WriteFile(alpha, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(draftPlan, "runAlpha", "runGamma", 1)
	changed = changed[:strings.Index(changed, "  - slug: gamma")]
	if err := os.WriteFile(plan, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	runDraftCmd(t, d, plan, manifest)

	got := readFile(t, alpha)
	if !strings.Contains(got, "Build the alpha.") || !strings.Contains(got, "runGamma") || strings.Count(got, "<!-- TODO -->") != 2 {
		t.Errorf("alpha after re-run:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "draft-body-gamma.md")); !os.IsNotExist(err) {
		t.Errorf("gamma body file still exists: %v", err)
	}
	if m := readFile(t, manifest); strings.Contains(m, "gamma") || strings.Count(m, "slug: alpha") != 1 {
		t.Errorf("manifest after re-run:\n%s", m)
	}
}

// writersPlan has one ticket per writer number (0 names none), then one verify
// ticket.
func writersPlan(writers ...int) string {
	var b strings.Builder
	b.WriteString("tickets:\n")
	for i, w := range writers {
		fmt.Fprintf(&b, "  - {slug: t%d, title: T, window: 40000, writer: %d}\n", i, w)
	}
	b.WriteString("  - {slug: check, title: Check, window: 40000, type: verify}\n")
	return b.String()
}

func TestTicketsDraft_WriterRulesRefuseThePlan(t *testing.T) {
	for name, tc := range map[string]struct {
		writers []int
		want    []string
	}{
		"over the limit":    {[]int{1, 1, 1, 1}, []string{"writer 1 has 4 tickets", "the limit is 3"}},
		"writer under four": {[]int{1, 0, 0}, []string{"t0: remove `writer`"}},
		"missing writer":    {[]int{1, 1, 2, 0}, []string{"t3: name its `writer`"}},
		"below one":         {[]int{-1, 1, 1, 2}, []string{"t0: writer -1 must be 1 or more"}},
		"all together":      {[]int{1, 1, 1, 1, 0}, []string{"writer 1 has 4 tickets", "t4: name its `writer`"}},
	} {
		t.Run(name, func(t *testing.T) {
			d, plan, manifest := draftSetup(t, writersPlan(tc.writers...))
			_, err := draftOut(t, d, plan, manifest)
			for _, want := range tc.want {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Errorf("err = %v, want %q", err, want)
				}
			}
			if written, _ := filepath.Glob(filepath.Join(filepath.Dir(manifest), "draft*")); len(written) != 0 {
				t.Errorf("a refused plan wrote %v", written)
			}
		})
	}
}

func TestTicketsDraft_PrintsWhoWritesEachTicket(t *testing.T) {
	for name, tc := range map[string]struct {
		writers []int
		want    []string
	}{
		"three per writer": {[]int{1, 1, 1, 2, 2, 2}, []string{"t0 (writer 1)", "t5 (writer 2)", "check (main session)"}},
		"under four":       {[]int{0, 0, 0}, []string{"t0 (main session)", "t2 (main session)"}},
	} {
		t.Run(name, func(t *testing.T) {
			d, plan, manifest := draftSetup(t, writersPlan(tc.writers...))
			out := mustDraft(t, d, plan, manifest)
			if !strings.Contains(out, "manifest: "+manifest+"\n") {
				t.Errorf("no manifest line:\n%s", out)
			}
			for _, want := range tc.want {
				slug, _, _ := strings.Cut(want, " ")
				line := want + ": " + filepath.Join(filepath.Dir(manifest), "draft-body-"+slug+".md") + "\n"
				if !strings.Contains(out, line) {
					t.Errorf("output lacks %q:\n%s", line, out)
				}
			}
		})
	}
}

func TestTicketsDraft_RerunKeepsWriterParts(t *testing.T) {
	d, plan, manifest := draftSetup(t, draftPlan)
	runDraftCmd(t, d, plan, manifest)
	alpha := filepath.Join(filepath.Dir(manifest), "draft-body-alpha.md")
	// The fenced "### Details" is generated-section text, so it is dropped.
	edited := strings.NewReplacer(
		"## What to build\n\n<!-- TODO -->", "## What to build\n\nBuild the alpha.",
		"## Acceptance criteria\n\n<!-- TODO -->", "## Acceptance criteria\n\n- [ ] it works",
		"\n## Where to look\n", "\n```\n### Details\nfenced text\n```\n\n### Details\n\nSeam note.\n\n## Where to look\n",
		"\n## Mock check\n", "\n### Details\n\nLook note.\n\n## Mock check\n",
	).Replace(readFile(t, alpha))
	if err := os.WriteFile(alpha, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	runDraftCmd(t, d, plan, manifest)

	got := readFile(t, alpha)
	for _, want := range []string{
		"Build the alpha.", "- [ ] it works",
		"\n### Details\n\nSeam note.\n\n## Where to look\n",
		"\n### Details\n\nLook note.\n\n## Mock check\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("alpha lacks %q after re-run:\n%s", want, got)
		}
	}
	if strings.Contains(got, "fenced text") {
		t.Errorf("a fenced heading was read as Details:\n%s", got)
	}
}

func TestTicketsDraft_AppendKeepsVerifyEntries(t *testing.T) {
	d, dir, vplan := verifySetup(t)
	drafts := designMap(t, d)
	onlyTools(t, false, "rg", "git")
	m := filepath.Join(dir, "both.yaml")
	if err := execute(t, []string{"tickets", "verify-plan", "mine:demo-impl", "--plan", vplan, "--manifest", m}, d); err != nil {
		t.Fatalf("verify-plan: %v", err)
	}
	// The draft below runs with --manifest, which a Design refuses.
	if err := os.RemoveAll(filepath.Dir(drafts)); err != nil {
		t.Fatal(err)
	}
	draftFixture(t, d) // after the removal, which would take its mocks too
	dplan := filepath.Join(dir, "draft-plan.yaml")
	if err := os.WriteFile(dplan, []byte(draftPlan), 0o644); err != nil {
		t.Fatal(err)
	}
	runDraftCmd(t, d, dplan, m)
	got := readFile(t, m)
	for _, want := range []string{"slug: verify\n", "slug: alpha\n", "slug: gamma\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("manifest lacks %q:\n%s", want, got)
		}
	}
	runDraftCmd(t, d, dplan, m)
	if again := readFile(t, m); strings.Count(again, "slug: verify\n") != 1 || strings.Count(again, "slug: alpha\n") != 1 {
		t.Errorf("re-run duplicated rows:\n%s", again)
	}
}

func TestTicketsDraft_BadPlanFails(t *testing.T) {
	d, plan, manifest := draftSetup(t, "tickets: []\n")
	if err := execute(t, []string{"tickets", "draft", "mine:demo-impl", "--plan", plan, "--manifest", manifest}, d); err == nil {
		t.Error("empty plan: want error")
	}
	if err := execute(t, []string{"tickets", "draft", "mine:demo-impl", "--plan", plan}, d); err == nil {
		t.Error("no --manifest: want error")
	}
}

// designMap makes epic "demo" of project "mine" a map, so demo is a Design,
// and returns its drafts folder.
func designMap(t *testing.T, d Deps) string {
	t.Helper()
	cwd, _ := d.Getwd()
	projectDir, _, _, err := tickets.ResolveEpicTarget(d.Dirs(), cwd, "mine:demo")
	if err != nil {
		t.Fatal(err)
	}
	mapDir := filepath.Join(projectDir, "demo")
	if err := os.MkdirAll(mapDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mapDir, "ticket.md"), []byte("---\nkind: map\nstatus: open\n---\n\n# demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(mapDir, "drafts")
}

func TestTicketsDraft_DesignKeepsFilesInTheMapDraftsFolder(t *testing.T) {
	for _, addr := range []string{"mine:demo-impl", "mine:demo"} {
		t.Run(addr, func(t *testing.T) {
			d, plan, _ := draftSetup(t, draftPlan)
			drafts := designMap(t, d)
			if err := execute(t, []string{"tickets", "draft", addr, "--plan", plan}, d); err != nil {
				t.Fatalf("draft: %v", err)
			}
			if m := readFile(t, filepath.Join(drafts, "manifest.yaml")); !strings.Contains(m, "slug: alpha\n") {
				t.Errorf("manifest:\n%s", m)
			}
			if body := readFile(t, filepath.Join(drafts, "draft-body-alpha.md")); !strings.Contains(body, "# Alpha thing") {
				t.Errorf("alpha body:\n%s", body)
			}
			if err := execute(t, []string{"tickets", "validate", "--all"}, d); err != nil {
				t.Errorf("validate --all with a drafts folder: %v", err)
			}
		})
	}
}

func TestTicketsDraft_ManifestFlagFollowsTheDesign(t *testing.T) {
	d, plan, manifest := draftSetup(t, draftPlan)

	err := execute(t, []string{"tickets", "draft", "mine:demo-impl", "--plan", plan}, d)
	if err == nil || !strings.Contains(err.Error(), "--manifest <manifest.yaml>") {
		t.Errorf("no Design, no --manifest: err = %v", err)
	}

	drafts := designMap(t, d)
	err = execute(t, []string{"tickets", "draft", "mine:demo-impl", "--plan", plan, "--manifest", manifest}, d)
	if err == nil || !strings.Contains(err.Error(), drafts) {
		t.Errorf("Design with --manifest: err = %v, want it to name %s", err, drafts)
	}
	for _, path := range []string{manifest, drafts} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("refused draft wrote %s: %v", path, err)
		}
	}
}

func TestTicketsDraft_MissingNamesFail(t *testing.T) {
	for name, tc := range map[string]struct{ old, new, want string }{
		"path":    {"cmd/alpha_test.go", "cmd/nope_test.go", "no such file"},
		"symbol":  {"runBeta", "runMissing", "no such symbol"},
		"pattern": {"calm, 1100px", "calm, 1100px, `-run 'TestNoSuch'`", "matches no Test function"},
		"flow":    {"Alpha thing", "Alpha thing for flow 9999", "flow 9999"},
	} {
		t.Run(name, func(t *testing.T) {
			d, plan, manifest := draftSetup(t, strings.Replace(draftPlan, tc.old, tc.new, 1))
			if name == "flow" {
				cwd, _ := d.Getwd()
				_ = os.MkdirAll(filepath.Join(cwd, "webui", "e2e"), 0o755)
				_ = os.WriteFile(filepath.Join(cwd, "webui", "e2e", "CATALOG.md"), []byte("- **1. one**\n"), 0o644)
			}
			out, err := draftOut(t, d, plan, manifest)
			if err == nil || !strings.Contains(out, "miss: ") || !strings.Contains(out, tc.want) {
				t.Errorf("err=%v out:\n%s", err, out)
			}
		})
	}
}

func TestTicketsDraft_GoodPlanStampsCallersFromGopls(t *testing.T) {
	d, plan, manifest := draftSetup(t, draftPlan)
	onlyTools(t, true, "rg", "git")
	out := mustDraft(t, d, plan, manifest)
	body := readFile(t, filepath.Join(filepath.Dir(manifest), "draft-body-alpha.md"))
	if !strings.Contains(body, "callers (verified at ") || !strings.Contains(body, "cmd/sym.go:8") {
		t.Errorf("body:\n%s", body)
	}
	if !strings.Contains(out, "draft took ") {
		t.Errorf("no wall-clock line:\n%s", out)
	}
}

func TestTicketsDraft_NoLSPFallsBackToRg(t *testing.T) {
	d, plan, manifest := draftSetup(t, draftPlan)
	onlyTools(t, false, "rg", "git")
	out := mustDraft(t, d, plan, manifest)
	body := readFile(t, filepath.Join(filepath.Dir(manifest), "draft-body-alpha.md"))
	if !strings.Contains(body, "callers (rg result, not verified: ") || strings.Contains(body, "verified at ") {
		t.Errorf("body:\n%s", body)
	}
	if !strings.Contains(body, "; check: `rg -n --no-heading -w -F -e 'runAlpha' .`)") {
		t.Errorf("callers lack the checking command:\n%s", body)
	}
	if strings.Contains(strings.ToLower(out), "judg") {
		t.Errorf("output claims a judgment check:\n%s", out)
	}
}

const factsPlan = `tickets:
  - slug: facts
    title: Facts thing
    window: 40000
    entry_symbols: [runAlpha]
    test_files: [webui/src/node.test.ts, webui/src/dom.test.ts, cmd/field_test.go, cmd/alpha_test.go, webui/e2e/flow.e2e.ts, webui/e2e/other.e2e.ts]
    make_targets: [web-types]
    helpers: [AlphaFn]
    migrations: true
    changed_fields: [Alpha.Field]
    changed_symbols: [AlphaFn]
    playwright:
      - {file: flow.e2e.ts, flows: [7], grep: "Seven"}
`

func factsFixture(t *testing.T, d Deps) {
	t.Helper()
	writeRepoFiles(t, d, map[string]string{
		"Makefile":               "web-types:\n\ttrue\n",
		"scripts/proc-cap":       "#!/bin/sh\n",
		"webui/package.json":     "{}\n",
		"webui/src/node.test.ts": "// @vitest-environment node\nimport 'x'\n",
		"webui/src/dom.test.ts":  "import 'x'\n",
		"webui/e2e/CATALOG.md":   "- **7. Seven.**\n- **12. Twelve.**\n- **13. Thirteen.**\n",
		"webui/e2e/flow.e2e.ts":  "test(\"7. Seven things\", async () => {})\ntest(\"8. Eight things\", async () => {})\n",
		"webui/e2e/other.e2e.ts": "test(\"12. Twelve\", async () => {})\ntest(\"unnumbered\", async () => {})\ntest(\"13. Thirteen\", async () => {})\n",
		"cmd/field.go":           "package cmd\n\ntype Alpha struct{ Field int }\n\nfunc useField(a Alpha) int { return a.Field }\n",
		"cmd/field_test.go":      "package cmd\n\nimport \"testing\"\n\nfunc TestField(t *testing.T) { _ = Alpha{Field: 1} }\n",
	})
}

func writeRepoFiles(t *testing.T, d Deps, files map[string]string) {
	t.Helper()
	cwd, _ := d.Getwd()
	for name, content := range files {
		p := filepath.Join(cwd, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTicketsDraft_PrintsEnvironmentFacts(t *testing.T) {
	d, plan, manifest := draftSetup(t, factsPlan)
	factsFixture(t, d)
	mustDraft(t, d, plan, manifest)
	body := readFile(t, filepath.Join(filepath.Dir(manifest), "draft-body-facts.md"))
	names := migrations.Default.Names()
	for _, want := range []string{
		fmt.Sprintf("highest migration number in use: %d (step %s)", len(names), names[len(names)-1]),
		"test environment of `webui/src/node.test.ts`: node",
		"test environment of `webui/src/dom.test.ts`: default",
		"make target `web-types` exists",
		"helper `AlphaFn` at cmd/sym.go:6",
		"playwright -g `Seven` on flow.e2e.ts: finds 1 test(s): 7. Seven things",
		"consumers (rg, not verified: cmd/field.go:",
		"existing tests mentioning it (rg, not verified: cmd/field_test.go:",
		"callers (rg result, not verified: ",
		"; check: `rg -n --no-heading -w -F -e 'Field' -g '!*_test.go' -g '!*.test.ts' -g '!*.test.tsx' -g '!*.e2e.ts' .`)",
		"; check: `rg -n --no-heading -w -F -e 'Field' -g '*_test.go' -g '*.test.ts' -g '*.test.tsx' -g '*.e2e.ts' .`)",
		"; check: `rg -n --no-heading -w -F -e 'AlphaFn' .`)",
		"\n- run: `gx brief go-test ./cmd` (runs under the scripts/proc-cap wrapper)\n",
		"\n- run: `gx brief -C webui vitest src/node.test.ts`\n",
		"\n- run: `gx brief -C webui vitest src/dom.test.ts`\n",
		"\n- run: `gx brief -C webui playwright e2e/flow.e2e.ts 7`\n- flow ids: 7\n",
		"\n- run: `gx brief -C webui playwright e2e/other.e2e.ts 12 13`\n- flow ids: 12, 13\n",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
	// Two Go test files of one package share a command.
	if n := strings.Count(body, "gx brief go-test"); n != 1 {
		t.Errorf("%d go-test lines, want 1:\n%s", n, body)
	}
	if regexp.MustCompile(`npx|grep `).MatchString(body) {
		t.Errorf("body names npx or grep:\n%s", body)
	}
}

func TestTicketsDraft_RunLinesAtRootAndForMissingDirs(t *testing.T) {
	plan := `tickets:
  - slug: root
    title: Root thing
    window: 40000
    test_files: [root_test.go, root.test.ts, root.e2e.ts, nodir/x_test.go, nodir/x.test.ts]
`
	d, planPath, manifest := draftSetup(t, plan)
	writeRepoFiles(t, d, map[string]string{
		"package.json": "{}\n",
		"root_test.go": "package root\n",
		"root.test.ts": "import 'x'\n",
		"root.e2e.ts":  "test(\"unnumbered\", async () => {})\n",
	})
	out, err := draftOut(t, d, planPath, manifest)
	if err == nil || !strings.Contains(out, "nodir/x_test.go") {
		t.Fatalf("err = %v, want a miss for the missing files:\n%s", err, out)
	}
	body := readFile(t, filepath.Join(filepath.Dir(manifest), "draft-body-root.md"))
	for _, want := range []string{
		"\n- run: `gx brief go-test .`\n",
		"\n- run: `gx brief vitest root.test.ts`\n",
		"\n- run: `gx brief playwright root.e2e.ts`\n",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
	if n := strings.Count(body, "- run: "); n != 3 {
		t.Errorf("%d run lines, want 3:\n%s", n, body)
	}
	for _, bad := range []string{"flow ids", "proc-cap"} {
		if strings.Contains(body, bad) {
			t.Errorf("body has %q:\n%s", bad, body)
		}
	}
}

// loggingGopls replaces the fake gopls of onlyTools with one in the given mode
// and refs (see runFakeLSP), and returns its event log.
func loggingGopls(t *testing.T, mode, refs string) string {
	t.Helper()
	gopls, err := exec.LookPath("gopls")
	if err != nil {
		t.Fatal(err)
	}
	// It rewrites the gopls it finds: refuse one outside the test's own PATH dir.
	if !strings.HasPrefix(gopls, os.TempDir()) && !strings.HasPrefix(gopls, "/var/folders/") && !strings.HasPrefix(gopls, "/tmp/") {
		t.Fatalf("loggingGopls would overwrite %s: call onlyTools first", gopls)
	}
	if err := os.Remove(gopls); err != nil {
		t.Fatal(err)
	}
	return fakeServer(t, gopls, mode, refs)
}

// goplsCalls is the number of references requests in the event log.
func goplsCalls(t *testing.T, log string) int {
	t.Helper()
	data, err := os.ReadFile(log)
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(data), "\nreferences ")
}

func TestTicketsDraft_GoplsFailureNotedOnceAndStopsGopls(t *testing.T) {
	plan := strings.Replace(factsPlan, "entry_symbols: [runAlpha]", "entry_symbols: [runAlpha, runBeta]", 1)
	d, planPath, manifest := draftSetup(t, plan)
	factsFixture(t, d)
	onlyTools(t, true, "rg", "git")
	log := loggingGopls(t, "boom", "")
	out := mustDraft(t, d, planPath, manifest)
	if n := strings.Count(out, "note: gopls failed"); n != 1 {
		t.Errorf("note count = %d:\n%s", n, out)
	}
	if !strings.Contains(out, "note: gopls failed (boom: no packages); used rg for 3 symbol(s)") {
		t.Errorf("note wording:\n%s", out)
	}
	if strings.Index(out, "note:") > strings.Index(out, "draft took") {
		t.Errorf("note must come before draft took:\n%s", out)
	}
	body := readFile(t, filepath.Join(filepath.Dir(manifest), "draft-body-facts.md"))
	if !strings.Contains(body, "rg result, not verified") {
		t.Errorf("body:\n%s", body)
	}
	if n := strings.Count(readFile(t, log), "pid "); n != 1 {
		t.Errorf("gopls started %d times, want once", n)
	}
}

func TestTicketsDraft_SymbolsSharingADeclarationShareOneGoplsCall(t *testing.T) {
	plan := strings.Replace(factsPlan, "entry_symbols: [runAlpha]", "entry_symbols: [runAlpha, pkg.runAlpha, runBeta]", 1)
	d, planPath, manifest := draftSetup(t, plan)
	factsFixture(t, d)
	onlyTools(t, true, "rg", "git")
	log := loggingGopls(t, "ok", "cmd/sym.go:8")
	mustDraft(t, d, planPath, manifest)
	symbols := 4 // runAlpha, pkg.runAlpha, runBeta, AlphaFn
	if n := goplsCalls(t, log); n == 0 || n >= symbols {
		t.Errorf("gopls called %d times for %d symbols, want fewer but not none", n, symbols)
	}
}

func TestTicketsDraft_FileEntries(t *testing.T) {
	// Each entry, whether it gets a caller list, and its one miss ("" for none).
	entries := []struct {
		entry   string
		callers bool
		miss    string
	}{
		{entry: "cmd/sym.go"},
		{entry: "sym.go"},
		{entry: "cmd/nope.go", miss: "cmd/nope.go: no such file"},
		{entry: "nobare.go", miss: "nobare.go: no such file anywhere in the repo"},
		{entry: "nodir/Dockerfile", miss: "`nodir/Dockerfile`: no such file"},
		{entry: "cmd/gone.go:12", miss: "`cmd/gone.go:12`: no such file"},
		{entry: "cmd/sym.go:runBeta", callers: true},
		{entry: "cmd/sym.go:elsewhere", miss: "cmd/sym.go:elsewhere: no such function in cmd/sym.go"},
		{entry: "cmd/nope.go:runBeta", miss: "cmd/nope.go:runBeta: no such file"},
		{entry: "cmd/a.ts:present", callers: true},
		{entry: "cmd/a.ts:absent", miss: "`cmd/a.ts:absent`: no `absent` in cmd/a.ts"},
	}
	plan := "tickets:\n  - slug: files\n    title: Files\n    window: 40000\n    entry_symbols:\n"
	var wantMisses []string
	for _, e := range entries {
		plan += "      - " + e.entry + "\n"
		if e.miss != "" {
			wantMisses = append(wantMisses, "miss: files: "+e.miss)
		}
	}
	d, planPath, manifest := draftSetup(t, plan)
	cwd, _ := d.Getwd()
	for name, content := range map[string]string{
		// A second runBeta: only a search limited to sym.go is sure to skip it.
		"dup.go": "package cmd\n\nfunc elsewhere() {}\n\nfunc runBeta() {}\n",
		"a.ts":   "export const present = 1\nconst absentee = 2\n",
	} {
		if err := os.WriteFile(filepath.Join(cwd, "cmd", name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	onlyTools(t, true, "rg", "git")
	log := loggingGopls(t, "ok", "cmd/sym.go:8")

	out, err := draftOut(t, d, planPath, manifest)
	if err == nil {
		t.Errorf("draft passed:\n%s", out)
	}
	var misses []string
	for l := range strings.SplitSeq(out, "\n") {
		if strings.HasPrefix(l, "miss: ") {
			misses = append(misses, l)
		}
	}
	slices.Sort(misses)
	slices.Sort(wantMisses)
	if !slices.Equal(misses, wantMisses) {
		t.Errorf("misses:\n%s\nwant:\n%s", strings.Join(misses, "\n"), strings.Join(wantMisses, "\n"))
	}
	body := readFile(t, filepath.Join(filepath.Dir(manifest), "draft-body-files.md"))
	for _, e := range entries {
		if got := strings.Contains(body, "  - `"+e.entry+"`\n    - callers ("); got != e.callers {
			t.Errorf("%s has callers = %v, want %v:\n%s", e.entry, got, e.callers, body)
		}
	}
	if calls := readFile(t, log); goplsCalls(t, log) != 1 || !strings.Contains(calls, "references cmd/sym.go 3:5 ") {
		t.Errorf("gopls calls:\n%s", calls)
	}
}

func TestTicketsDraft_NoLSPFlagSkipsGoplsSilently(t *testing.T) {
	d, plan, manifest := draftSetup(t, factsPlan)
	factsFixture(t, d)
	onlyTools(t, true, "rg", "git")
	log := loggingGopls(t, "boom", "")
	var buf bytes.Buffer
	d.Env.Stdout = &buf
	if err := execute(t, []string{"tickets", "draft", "mine:demo-impl", "--plan", plan, "--manifest", manifest, "--no-lsp"}, d); err != nil {
		t.Fatalf("draft: %v\n%s", err, buf.String())
	}
	if strings.Contains(buf.String(), "note:") {
		t.Errorf("unexpected note:\n%s", buf.String())
	}
	if n := goplsCalls(t, log); n != 0 {
		t.Errorf("gopls called %d times", n)
	}
}

func TestTicketsDraft_MissingMakeTargetAndAnchoredPatternFail(t *testing.T) {
	plan := strings.Replace(factsPlan, "[web-types]", "[no-such-target]", 1)
	plan = strings.Replace(plan, `"Seven"`, `"^7"`, 1)
	d, planPath, manifest := draftSetup(t, plan)
	factsFixture(t, d)
	out, err := draftOut(t, d, planPath, manifest)
	if err == nil {
		t.Fatalf("draft passed:\n%s", out)
	}
	for _, want := range []string{"make target `no-such-target` is not in Makefile", "finds no tests"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestTicketsDraft_MarkerBodyRefusedByPublishAndLint(t *testing.T) {
	d, plan, manifest := draftSetup(t, draftPlan)
	runDraftCmd(t, d, plan, manifest)
	err := execute(t, []string{"tickets", "publish", "mine:e", "--manifest", manifest, "--dry-run"}, d)
	if err == nil || !strings.Contains(err.Error(), "alpha: waiting") {
		t.Fatalf("publish --dry-run err = %v, want alpha refused as not handed in", err)
	}
	// Without the progress file the manifest is not gated: the marker refuses.
	if err := os.Remove(ticketspec.ProgressPath(manifest)); err != nil {
		t.Fatal(err)
	}
	err = execute(t, []string{"tickets", "publish", "mine:e", "--manifest", manifest, "--dry-run"}, d)
	if err == nil || !strings.Contains(err.Error(), "<!-- TODO -->") {
		t.Fatalf("publish --dry-run err = %v, want a marker refusal", err)
	}
	if err := execute(t, []string{"tickets", "publish", "mine:e", "--manifest", manifest, "--dry-run", "--allow-check-misses"}, d); err == nil {
		t.Error("--allow-check-misses must not skip the marker check")
	}
}
