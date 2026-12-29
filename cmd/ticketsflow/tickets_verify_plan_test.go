package ticketsflow

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/ticketspec"
)

const (
	verifySpecEntries = "## User Stories\n\n" +
		"1. As an agent, I want a, so that b.\n" +
		"2. As an agent, I want c, so that\n   d.\n" +
		"3. As an agent, I want e, so that f.\n\n" +
		"## Verification\n\n" +
		"1. Run `echo {{b}}` and check `{{commit}}` is kept.\n" +
		"2. Flow \"x\" at 1100px.\n   Second line.\n\n   After a blank line.\n" +
		"3. Run `go test`.\n\n"
	verifySpecTail  = "## Out of Scope\n\n- Nothing {{here}}.\n\n## Further Notes\n\nx\n"
	mockStatesIntro = "**Mock states** (fixture scenario `demo`)\n\n"
	calmLine        = "- `$(gx tickets root)/demo/mocks/01.html`, calm, 1100px,\n  parts: top-bar."
	busyLine        = "- `$(gx tickets root)/demo/mocks/01.html`, busy, 1100px, parts: tray."

	// verifyRepo's spec has no Mock states list, so a plan need not name any.
	verifySpecNoMocks = verifySpecEntries + verifySpecTail
	calmSpec          = verifySpecEntries + mockStatesIntro + calmLine + "\n\n" + verifySpecTail
	verifySpec        = verifySpecEntries + mockStatesIntro + calmLine + "\n" + busyLine + "\n\n" + verifySpecTail
)

func writeDemoSpec(t *testing.T, d Deps, spec string) {
	t.Helper()
	cwd, _ := d.Getwd()
	testutil.WriteFile(t, filepath.Join(cwd, "docs", "specs"), "demo.md", spec)
}

const (
	smallPlan = "scenario: demo\nstories:\n  - story: 1\n    cli_checks: 1\n  - story: 2\n    mock_states: [calm]\n  - story: 3\n    skill_quotes: 1\n"
	bigPlan   = "scenario: demo\nstories:\n  - story: 1\n    web_flows: 8\n  - story: 2\n    web_flows: 8\n  - story: 3\n    web_flows: 8\n"
)

func TestVerifyPlan_FollowOnParts(t *testing.T) {
	const fixPlan = `scenario: demo
stories:
  - story: 1
    cli_checks: 1
    finding: Wrong result
    fix_ticket: "01"
  - story: 2
    mock_states: [calm]
    finding: Tray is empty
    fix_ticket: mine:demo-impl/02
  - story: 3
    skill_quotes: 1
    finding: Missing example
    fix_ticket: "01"
`
	for _, tc := range []struct {
		name, plan, round string
		capStop           bool
		windows           []int
		blockers          [][]string
	}{
		{"next round", fixPlan, "2", false, []int{44_000}, [][]string{{"01", "02"}}},
		{"split", strings.Replace(fixPlan, "cli_checks: 1", "web_flows: 2", 1), "2", false,
			[]int{45_000, 41_000}, [][]string{{"01"}, {"02", "01"}}},
		{"cap stop", smallPlan, "1", true, []int{44_000}, [][]string{nil}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, project, _, plan, _ := verifyRepo(t, tc.plan)
			writeDemoSpec(t, d, verifySpec)
			epic := filepath.Join(project, "demo-impl")
			testutil.Mkdir(t, filepath.Join(epic, "issues"))
			testutil.WriteFile(t, epic, "ticket.md", "---\nstatus: open\n---\n")
			for _, id := range []string{"01", "02", "03"} {
				testutil.WriteFile(t, filepath.Join(epic, "issues"), id+"-test.md",
					ticketFrontmatter(id, "")+"\n# Ticket "+id+"\n")
			}
			args := []string{"tickets", "verify-parts", "mine:demo-impl", "--plan", plan, "--round", tc.round}
			if tc.capStop {
				args = append(args, "--cap-stop")
			}
			if err := execute(t, args, d); err != nil {
				t.Fatalf("generate verify part drafts: %v", err)
			}
			var parts []struct {
				Type      string   `yaml:"type"`
				Window    int      `yaml:"expected_context_window"`
				BlockedBy []string `yaml:"blocked_by"`
				Body      string   `yaml:"body"`
			}
			if err := yaml.Unmarshal([]byte(publishOut(d)), &parts); err != nil {
				t.Fatalf("decode part drafts: %v", err)
			}
			if len(parts) != len(tc.windows) {
				t.Fatalf("got %d drafts, want %d", len(parts), len(tc.windows))
			}
			var all strings.Builder
			for i, p := range parts {
				if p.Type != "verify" || p.Window != tc.windows[i] || !slices.Equal(p.BlockedBy, tc.blockers[i]) {
					t.Errorf("part %d: type = %q, window = %d, blockers = %v; want verify, %d, %v", i+1, p.Type, p.Window, p.BlockedBy, tc.windows[i], tc.blockers[i])
				}
				wantLines(t, p.Body, "Round: "+tc.round+"\nRole: part", "Spec: docs/specs/demo.md", "Fixture scenario: demo")
				all.WriteString(p.Body)
			}
			body := all.String()
			firstEstimate := "3K"
			if tc.name == "split" {
				firstEstimate = "20K"
			}
			wantLines(t, body, "## Story 1 (estimate "+firstEstimate+")", "## Story 2 (estimate 0K)", "## Story 3 (estimate 2K)",
				"1. As an agent, I want a, so that b.", "2. As an agent, I want c, so that\n   d.", "3. As an agent, I want e, so that f.",
				"1. Run `echo \\{{b}}` and check `\\{{commit}}` is kept.", "2. Flow \"x\" at 1100px.\n   Second line.\n\n   After a blank line.", "3. Run `go test`.",
				"(estimate 14K)", "- `$(gx tickets root)/demo/mocks/01.html`, calm, 1100px,\n  parts: top-bar.")
			cmds := map[string]string{
				"Story 1":     "gx tickets verified add <addr> --unit 'Story 1'",
				"Story 2":     "gx tickets verified add <addr> --unit 'Story 2'",
				"Story 3":     "gx tickets verified add <addr> --unit 'Story 3'",
				"Mock states": "gx tickets mock check <addr> (for a terminal mock: gx tickets mock add <addr> --terminal --mock '<mock path>' --state calm ",
			}
			for unit, cmd := range cmds {
				if n := strings.Count(body, cmd); n != 1 {
					t.Errorf("record command for %s occurs %d times, want once\n%s", unit, n, body)
				}
			}
			if tc.capStop {
				if strings.Contains(body, "Finding:") || strings.Contains(body, "Fix ticket:") {
					t.Errorf("cap-stop part has fix metadata:\n%s", body)
				}
			} else {
				wantLines(t, body, "Finding: Wrong result", "Finding: Tray is empty", "Finding: Missing example",
					"Fix ticket: mine:demo-impl/01", "Fix ticket: mine:demo-impl/02")
			}
		})
	}
}

func TestVerifyPlan_FollowOnFixCommit(t *testing.T) {
	const head = "scenario: demo\nstories:\n"
	story1 := "  - story: 1\n    cli_checks: 1\n    finding: Wrong result\n"
	story2 := "  - story: 2\n    skill_quotes: 1\n    finding: Tray is empty\n"
	for _, tc := range []struct {
		name, plan string
		capStop    bool
		wantErr    string // empty means success
		blockers   []string
		wantLines  []string
	}{
		{name: "commit only", plan: head + story1 + "    fix_commit: abc1234\n",
			wantLines: []string{"Finding: Wrong result", "Fix commit: abc1234"}},
		{name: "mixed round blocks on the ticket only", plan: head + story1 + "    fix_commit: ABCDEF1234\n" + story2 + "    fix_ticket: \"02\"\n",
			blockers: []string{"02"}, wantLines: []string{"Fix commit: ABCDEF1234", "Fix ticket: mine:demo-impl/02"}},
		{name: "both keys", plan: head + story1 + "    fix_commit: abc1234\n    fix_ticket: \"01\"\n", wantErr: "story 1"},
		{name: "neither key", plan: head + story1, wantErr: "story 1"},
		{name: "short sha", plan: head + story1 + "    fix_commit: abc12\n", wantErr: "story 1 fix_commit"},
		{name: "not hex", plan: head + story1 + "    fix_commit: xyz12345\n", wantErr: "story 1 fix_commit"},
		{name: "cap stop", plan: head + "  - story: 1\n    cli_checks: 1\n    fix_commit: abc1234\n", capStop: true, wantErr: "story 1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, project, _, plan, _ := verifyRepo(t, tc.plan)
			epic := filepath.Join(project, "demo-impl")
			testutil.Mkdir(t, filepath.Join(epic, "issues"))
			testutil.WriteFile(t, epic, "ticket.md", "---\nstatus: open\n---\n")
			for _, id := range []string{"01", "02"} {
				testutil.WriteFile(t, filepath.Join(epic, "issues"), id+"-test.md", ticketFrontmatter(id, "")+"\n# Ticket "+id+"\n")
			}
			round := "2"
			args := []string{"tickets", "verify-parts", "mine:demo-impl", "--plan", plan, "--round", round}
			if tc.capStop {
				args = append(args, "--cap-stop")
			}
			err := execute(t, args, d)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want one containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("generate verify part drafts: %v", err)
			}
			var parts []verifyPartDraft
			if err := yaml.Unmarshal([]byte(publishOut(d)), &parts); err != nil {
				t.Fatalf("decode part drafts: %v", err)
			}
			if len(parts) != 1 || !slices.Equal(parts[0].BlockedBy, tc.blockers) {
				t.Fatalf("parts = %+v, want one part blocked by %v", parts, tc.blockers)
			}
			wantLines(t, parts[0].Body, tc.wantLines...)
		})
	}
}

func TestVerifyParts_KeepsStoryScenarios(t *testing.T) {
	const retained = "scenario: demo\nstories:\n" +
		"  - {story: 1, cli_checks: 1, scenarios: [squash-merge]}\n" +
		"  - {story: 2, skill_quotes: 1, scenarios: [epic-diff, squash-merge]}\n" +
		"  - {story: 3, skill_quotes: 1}\n"
	d, project, _, _, _ := verifyRepo(t, retained)
	cwd, _ := d.Getwd()
	testutil.WriteFile(t, cwd, "plan.yaml", retained)
	// Save the plan the way verify-plan --manifest does, then reload it.
	manifest := filepath.Join(t.TempDir(), "manifest.yaml")
	if err := execute(t, []string{"tickets", "verify-plan", "mine:demo-impl", "--plan", filepath.Join(cwd, "plan.yaml"), "--manifest", manifest}, d); err != nil {
		t.Fatalf("verify-plan: %v", err)
	}
	saved, err := os.ReadFile(filepath.Join(project, "demo", "verify-plans", "demo-impl.yaml"))
	if err != nil || !strings.Contains(string(saved), "epic-diff") {
		t.Fatalf("retained plan lost the story scenarios (err %v):\n%s", err, saved)
	}
	fresh := d
	fresh.Stdout = &bytes.Buffer{}
	selection := filepath.Join(t.TempDir(), "selection.yaml")
	testutil.WriteFile(t, filepath.Dir(selection), "selection.yaml",
		"stories:\n  - {story: 1, finding: F1, fix_commit: abc1234}\n  - {story: 2, finding: F2, fix_commit: abc1234}\n  - {story: 3, finding: F3, fix_commit: abc1234}\n")
	if err := execute(t, []string{"tickets", "verify-parts", "mine:demo-impl", "--selection", selection, "--round", "2"}, fresh); err != nil {
		t.Fatalf("verify-parts: %v", err)
	}
	var parts []verifyPartDraft
	if err := yaml.Unmarshal([]byte(publishOut(fresh)), &parts); err != nil {
		t.Fatal(err)
	}
	if len(parts) != 1 {
		t.Fatalf("got %d parts, want 1", len(parts))
	}
	wantLines(t, parts[0].Body, "Fixture scenario: squash-merge, epic-diff, demo\n")
}

func TestVerifyParts_LoneSpecLookup(t *testing.T) {
	for _, tc := range []struct {
		name, epic string
		tracker    bool
	}{
		{name: "non-Slice repo spec", epic: "standalone"},
		{name: "Slice tracker spec", epic: "demo-impl", tracker: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, project, manifest := setupPublish(t)
			cwd, err := d.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			epic := filepath.Join(project, tc.epic)
			testutil.Mkdir(t, epic)
			testutil.WriteFile(t, epic, "ticket.md", "---\nstatus: open\n---\n")
			specPath := filepath.Join("docs", "specs", tc.epic+".md")
			specFile := filepath.Join(cwd, specPath)
			if tc.tracker {
				writeMapDesign(t, project, "demo", tc.epic)
				specPath = filepath.Join(epic, "spec.md")
				specFile = specPath
			}
			testutil.Mkdir(t, filepath.Dir(specFile))
			testutil.WriteFile(t, filepath.Dir(specFile), filepath.Base(specFile), verifySpec)
			plan := filepath.Join(filepath.Dir(manifest), "plan.yaml")
			testutil.WriteFile(t, filepath.Dir(plan), filepath.Base(plan), smallPlan)

			args := []string{"tickets", "verify-parts", "mine:" + tc.epic, "--plan", plan, "--round", "1", "--cap-stop"}
			if err := execute(t, args, d); err != nil {
				t.Fatalf("render lone follow-on parts: %v", err)
			}
			var parts []struct {
				Body string `yaml:"body"`
			}
			if err := yaml.Unmarshal([]byte(publishOut(d)), &parts); err != nil {
				t.Fatalf("decode part drafts: %v", err)
			}
			if len(parts) != 1 {
				t.Fatalf("got %d drafts, want 1", len(parts))
			}
			wantLines(t, parts[0].Body, "Spec: "+filepath.ToSlash(specPath), "Round: 1\nRole: part",
				"## Story 2 (estimate 0K)", "2. Flow \"x\" at 1100px.", "calm, 1100px")
		})
	}
}

// writeMapDesign writes the `kind: map` epic name in project, listing the
// given Slice epics (each its own branch) when there are any.
func writeMapDesign(t *testing.T, project, name string, slices ...string) {
	t.Helper()
	fm := "---\nkind: map\nstatus: open\n"
	if len(slices) > 0 {
		fm += "slices:\n"
		for _, s := range slices {
			fm += "  - epic: " + s + "\n    branch: " + s + "\n"
		}
	}
	testutil.Mkdir(t, filepath.Join(project, name))
	testutil.WriteFile(t, filepath.Join(project, name), "ticket.md", fm+"---\n")
}

// verifyRepo is a project with the demo map, docs/specs/demo.md, a plan file and a manifest path.
func verifyRepo(t *testing.T, plan string) (d Deps, project, dir, planPath, manifest string) {
	t.Helper()
	d, project, manifest = setupPublish(t)
	writeMapDesign(t, project, "demo")
	cwd, _ := d.Getwd()
	for _, sub := range []string{"docs/specs", "testutil/gxfixture"} {
		if err := os.MkdirAll(filepath.Join(cwd, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeDemoSpec(t, d, verifySpecNoMocks)
	dir = filepath.Dir(manifest)
	planPath = filepath.Join(dir, "plan.yaml")
	if err := os.WriteFile(planPath, []byte(plan), 0o644); err != nil {
		t.Fatal(err)
	}
	return d, project, dir, planPath, manifest
}

func TestVerifyPlan_TablePrintsEstimates(t *testing.T) {
	out, err := runIn(t, t.TempDir(), "tickets", "verify-plan", "--table")
	if err != nil {
		t.Fatalf("--table: %v", err)
	}
	wantLines(t, out, "web flow", "10K", "CLI check", "3K", "Go test run", "4K", "skill quote", "2K",
		"mock state", "14K", "part base", "25K", "collect estimate", "35K + 3.5K/part", "split limit", "45K")
}

func TestVerifyPlan_PrintsEntries(t *testing.T) {
	d, _, _, plan, _ := verifyRepo(t, "stories:\n  - story: 1\n    web_flows: 8\n  - story: 2\n    web_flows: 1\n")
	if err := execute(t, []string{"tickets", "verify-plan", "mine:demo-impl", "--plan", plan}, d); err != nil {
		t.Fatalf("verify-plan: %v", err)
	}
	wantLines(t, publishOut(d), "verify-part-1: window=105K", "over budget", "verify-part-2:", "verify-collect: window=42K blocked_by=verify-part-1,verify-part-2")
}

func TestVerifyPlan_SecondSliceReadsTheDesignSpec(t *testing.T) {
	d, project, _, plan, _ := verifyRepo(t, "stories:\n  - story: 1\n    web_flows: 1\n")
	writeMapDesign(t, project, "demo", "demo-impl", "demo-part-2")
	// No draft manifest says which Slice owns a line, so none is checked.
	writeDemoSpec(t, d, verifySpec)
	if err := execute(t, []string{"tickets", "verify-plan", "mine:demo-part-2", "--plan", plan}, d); err != nil {
		t.Fatalf("verify-plan: %v", err)
	}
	wantLines(t, publishOut(d), "verify: window=35K stories=[1]")
}

func TestVerifyPlan_LetteredStoriesPrintAsWritten(t *testing.T) {
	d, _, _, plan, _ := verifyRepo(t, "stories:\n  - story: 36\n  - story: 36a\n")
	cwd, _ := d.Getwd()
	testutil.WriteFile(t, filepath.Join(cwd, "docs", "specs"), "demo.md",
		"## User Stories\n\n36. A\n36a. B\n\n## Verification\n\nBoth (stories 30 to 40)\n\n- check\n")
	if err := execute(t, []string{"tickets", "verify-plan", "mine:demo-impl", "--plan", plan}, d); err != nil {
		t.Fatalf("verify-plan: %v", err)
	}
	wantLines(t, publishOut(d), "stories=[36 36a]")
}

func TestVerifyPlan_NonSliceEpicIsRefused(t *testing.T) {
	d, _, _, plan, _ := verifyRepo(t, "stories:\n  - story: 1\n    web_flows: 1\n")
	err := execute(t, []string{"tickets", "verify-plan", "mine:other-impl", "--plan", plan}, d)
	if err == nil || !strings.Contains(err.Error(), `epic "other-impl" is not a Slice of any Design`) {
		t.Errorf("err = %v, want a not-a-Slice refusal naming the epic", err)
	}
}

func TestNotASlice_CorruptManifest(t *testing.T) {
	project := t.TempDir()
	writeMapDesign(t, project, "demo")
	manifest := ticketspec.DraftManifestPath(filepath.Join(project, "demo"))
	testutil.Mkdir(t, filepath.Dir(manifest))
	testutil.WriteFile(t, filepath.Dir(manifest), filepath.Base(manifest), "slices: [\n")

	err := notASlice(project, "demo-impl")

	if err == nil || !strings.Contains(err.Error(), manifest) {
		t.Errorf("err = %v, want a refusal with the read error of %s", err, manifest)
	}
}

func TestVerifyPlan_BadPlanFails(t *testing.T) {
	d, _, dir, _, _ := verifyRepo(t, "stories: []\n")
	empty := filepath.Join(dir, "plan.yaml")
	if err := execute(t, []string{"tickets", "verify-plan", "mine:demo-impl", "--plan", empty}, d); err == nil {
		t.Error("empty plan: want error")
	}
	if err := execute(t, []string{"tickets", "verify-plan", "mine:demo-impl", "--plan", filepath.Join(dir, "missing.yaml")}, d); err == nil {
		t.Error("missing plan: want error")
	}
	if err := execute(t, []string{"tickets", "verify-plan", "mine:demo-impl"}, d); err == nil {
		t.Error("no --plan: want error")
	}
}

func readManifestFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestVerifyPlan_OnePartWritesLoneEntry(t *testing.T) {
	d, _, dir, plan, _ := verifyRepo(t, smallPlan)
	writeDemoSpec(t, d, calmSpec)
	if err := execute(t, []string{"tickets", "verify-plan", "mine:demo-impl", "--plan", plan, "--manifest", filepath.Join(dir, "verify.yaml")}, d); err != nil {
		t.Fatalf("verify-plan: %v", err)
	}
	got := readManifestFile(t, filepath.Join(dir, "verify.yaml"))
	if !strings.Contains(got, "slug: verify\n") || strings.Contains(got, "verify-collect") || strings.Contains(got, "verify-part") {
		t.Errorf("manifest:\n%s", got)
	}
	body := readManifestFile(t, filepath.Join(dir, "verify-body-verify.md"))
	for _, want := range []string{"Round: 1\n", "docs/specs/demo.md", "Fixture scenario: demo", "## Out of Scope", "(estimate 14K)"} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "Role:") {
		t.Errorf("lone ticket has a Role line:\n%s", body)
	}
}

func TestVerifyPlan_SeveralPartsWriteCollect(t *testing.T) {
	d, _, dir, plan, _ := verifyRepo(t, bigPlan)
	m := filepath.Join(dir, "verify.yaml")
	if err := execute(t, []string{"tickets", "verify-plan", "mine:demo-impl", "--plan", plan, "--manifest", m}, d); err != nil {
		t.Fatalf("verify-plan: %v", err)
	}
	got := readManifestFile(t, m)
	for _, slug := range []string{"verify-part-1", "verify-part-2", "verify-part-3", "verify-collect"} {
		if !strings.Contains(got, "slug: "+slug+"\n") {
			t.Errorf("manifest missing %s:\n%s", slug, got)
		}
	}
	if strings.Contains(got, "parent") {
		t.Errorf("manifest has a parent:\n%s", got)
	}
	if n := strings.Count(got, "blocked_by:"); n != 1 {
		t.Errorf("only the collect entry has blockers, got %d:\n%s", n, got)
	}
	collect := readManifestFile(t, filepath.Join(dir, "verify-body-verify-collect.md"))
	if !strings.Contains(collect, "Role: collect") || !strings.Contains(collect, "Nothing") {
		t.Errorf("collect body:\n%s", collect)
	}
	part := readManifestFile(t, filepath.Join(dir, "verify-body-verify-part-1.md"))
	if !strings.Contains(part, "Role: part") || strings.Contains(part, "Out of Scope") {
		t.Errorf("part body:\n%s", part)
	}
}

func TestVerifyPlan_MissingStoryFails(t *testing.T) {
	d, _, dir, plan, _ := verifyRepo(t, "stories:\n  - story: 9\n    cli_checks: 1\n")
	m := filepath.Join(dir, "verify.yaml")
	err := execute(t, []string{"tickets", "verify-plan", "mine:demo-impl", "--plan", plan, "--manifest", m}, d)
	if err == nil || !strings.Contains(err.Error(), "story 9") {
		t.Fatalf("err = %v, want a story 9 error", err)
	}
	if _, statErr := os.Stat(m); !os.IsNotExist(statErr) {
		t.Errorf("manifest written despite error: %v", statErr)
	}
}

func TestVerifyPlan_MissingMockStateFails(t *testing.T) {
	d, _, dir, plan, _ := verifyRepo(t, "stories:\n  - story: 1\n    mock_states: [nosuch]\n")
	writeDemoSpec(t, d, verifySpec)
	err := execute(t, []string{"tickets", "verify-plan", "mine:demo-impl", "--plan", plan, "--manifest", filepath.Join(dir, "v.yaml")}, d)
	if err == nil || !strings.Contains(err.Error(), "nosuch") {
		t.Fatalf("err = %v, want a nosuch error", err)
	}
}

func TestVerifyPlan_NoGxFixtureDropsMockStates(t *testing.T) {
	d, _, dir, plan, _ := verifyRepo(t, "scenario: demo\nstories:\n  - story: 1\n    web_flows: 1\n    mock_states: [nosuch]\n")
	cwd, _ := d.Getwd()
	if err := os.RemoveAll(filepath.Join(cwd, "testutil")); err != nil {
		t.Fatal(err)
	}
	m := filepath.Join(dir, "v.yaml")
	if err := execute(t, []string{"tickets", "verify-plan", "mine:demo-impl", "--plan", plan, "--manifest", m}, d); err != nil {
		t.Fatalf("verify-plan: %v", err)
	}
	wantLines(t, publishOut(d), "no testutil/gxfixture: dropped fixture scenario demo, mock states nosuch\n", "verify: window=35K")
	wantLines(t, readManifestFile(t, m), "expected_context_window: 35000\n")
	body := readManifestFile(t, filepath.Join(dir, "verify-body-verify.md"))
	wantLines(t, body, "Fixture scenario: none\n")
	wantNoLines(t, body, "## Mock states")
}

// plannedDesign writes the demo Design's draft manifest with the given `slices`
// records and one drafted ticket, and returns its path. The map lists no Slice.
func plannedDesign(t *testing.T, project, records string) string {
	t.Helper()
	path := ticketspec.DraftManifestPath(filepath.Join(project, "demo"))
	testutil.Mkdir(t, filepath.Dir(path))
	testutil.WriteFile(t, filepath.Dir(path), filepath.Base(path),
		"slices:\n"+records+"tickets:\n  - slug: a\n    type: implement\n    body: draft-body-a.md\n")
	return path
}

const splitRecords = "  - {title: One, delivers: x, stories: [\"1\", \"2\"], epic: demo-impl-1}\n" +
	"  - {title: Two, delivers: y, stories: [\"3\"], epic: demo-impl-2}\n"

func TestVerifyPlan_RetainsSlicePlansForFollowOnParts(t *testing.T) {
	const first = `scenario: demo
stories:
  - {story: 1, group: shared, cli_checks: 1, mock_states: [calm]}
  - {story: 2, web_flows: 2}
  - {story: 4, group: shared, cli_checks: 1}
`
	const second = "scenario: demo\nstories:\n  - {story: 3, skill_quotes: 1, mock_states: [busy]}\n"
	d, project, dir, _, _ := verifyRepo(t, first)
	cwd, err := d.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	spec := strings.Replace(verifySpec, "\n\n## Verification", "\n4. As an agent, I want g, so that h.\n\n## Verification", 1)
	spec = strings.Replace(spec, "\n\n**Mock states**", "\n4. Run another CLI check.\n\n**Mock states**", 1)
	testutil.WriteFile(t, filepath.Join(cwd, "docs", "specs"), "demo.md", spec)
	records := strings.Replace(splitRecords, `"2"]`, `"2", "4"]`, 1)
	manifest := plannedDesign(t, project, records)
	manifestBody := "slices:\n" + records + "tickets:\n" +
		"  - {slug: a, type: implement, body: a.md, slice: 1}\n" +
		"  - {slug: b, type: implement, body: b.md, slice: 2, blocked_by: [a]}\n"
	testutil.WriteFile(t, filepath.Dir(manifest), filepath.Base(manifest), manifestBody)
	for _, name := range []string{"a.md", "b.md"} {
		testutil.WriteFile(t, filepath.Dir(manifest), name, readManifestFile(t, filepath.Join(dir, name)))
	}
	testutil.Mkdir(t, filepath.Join(project, "demo", "mocks"))
	testutil.WriteFile(t, filepath.Join(project, "demo", "mocks"), "01.html", "<html></html>")
	plan := func(epic, body, output string) {
		t.Helper()
		path := filepath.Join(dir, "plan.yaml")
		testutil.WriteFile(t, dir, "plan.yaml", body)
		if err := execute(t, []string{"tickets", "verify-plan", epic, "--plan", path, "--manifest", output}, d); err != nil {
			t.Fatalf("plan %s: %v", epic, err)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	const one, two = "mine:demo-impl-1", "mine:demo-impl-2"
	plan(one, first, manifest)
	if err := os.Remove(filepath.Join(cwd, "testutil", "gxfixture")); err != nil {
		t.Fatal(err)
	}
	plan(two, second, manifest)
	if err := execute(t, []string{"tickets", "publish", "mine:demo-impl", "--manifest", manifest, "--allow-check-misses"}, d); err != nil {
		t.Fatalf("publish both Slices: %v", err)
	}

	followOn := func(epic, body string, roundArgs ...string) []verifyPartDraft {
		t.Helper()
		selectionDir := t.TempDir()
		testutil.WriteFile(t, selectionDir, "selection.yaml", body)
		path := filepath.Join(selectionDir, "selection.yaml")
		fresh := d
		fresh.Stdout = &bytes.Buffer{}
		args := append([]string{"tickets", "verify-parts", epic, "--selection", path}, roundArgs...)
		if err := execute(t, args, fresh); err != nil {
			t.Fatalf("generate follow-on parts from retained plan for %s: %v", epic, err)
		}
		var parts []verifyPartDraft
		if err := yaml.Unmarshal([]byte(publishOut(fresh)), &parts); err != nil {
			t.Fatalf("decode part drafts: %v", err)
		}
		return parts
	}

	plan(two, second, filepath.Join(dir, "replan-two.yaml"))
	capParts := followOn(one, "stories: [{story: 4}, {story: 2}, {story: 1}]\n", "--round", "1", "--cap-stop")
	if len(capParts) != 2 {
		t.Fatalf("cap stop produced %d parts, want 2", len(capParts))
	}
	for _, part := range capParts {
		if part.ExpectedContextWindow != 45_000 || len(part.BlockedBy) != 0 {
			t.Errorf("cap part %s: window = %d, blockers = %v", part.Slug, part.ExpectedContextWindow, part.BlockedBy)
		}
	}
	wantLines(t, capParts[0].Body, "stories 1, 4", "## Story 1 (estimate 3K)", "## Story 4 (estimate 3K)", "calm, 1100px")
	wantLines(t, capParts[1].Body, "## Story 2 (estimate 20K)")
	if strings.Contains(capParts[1].Body, "calm, 1100px") {
		t.Error("story 2 received the other part's mock state")
	}
	selected := followOn(one, "stories: [{story: 4}]\n", "--round", "1", "--cap-stop")
	if len(selected) != 1 || selected[0].ExpectedContextWindow != 28_000 || !strings.Contains(selected[0].Body, "## Story 4 (estimate 3K)") {
		t.Fatalf("single-story selection = %+v, want just story 4 in a 28K part", selected)
	}

	plan(one, "stories: [{story: 1}]\n", filepath.Join(dir, "replan-one.yaml"))
	fixParts := followOn(two, "stories: [{story: 3, finding: Missing example, fix_ticket: '01'}]\n", "--round", "2")
	if len(fixParts) != 1 || fixParts[0].ExpectedContextWindow != 27_000 || !slices.Equal(fixParts[0].BlockedBy, []string{"01"}) {
		t.Fatalf("fix parts = %+v, want one 27K part blocked by 01", fixParts)
	}
	wantLines(t, fixParts[0].Body, "Round: 2", "## Story 3 (estimate 2K)", "Finding: Missing example", "Fix ticket: mine:demo-impl-2/01")
	if strings.Contains(fixParts[0].Body, "busy, 1100px") || strings.Contains(fixParts[0].Body, "Fixture scenario: demo") {
		t.Errorf("retained plan kept fixture-only items after normalization:\n%s", fixParts[0].Body)
	}
}

func TestVerifyPlan_SplitWritesEntriesPerSlice(t *testing.T) {
	d, project, dir, plan, _ := verifyRepo(t, "stories:\n  - story: 1\n    web_flows: 8\n  - story: 2\n    web_flows: 8\n")
	m := plannedDesign(t, project, splitRecords)
	testutil.WriteFile(t, dir, "two.yaml", "stories:\n  - story: 3\n")
	run := func(epic, planPath string) {
		t.Helper()
		if err := execute(t, []string{"tickets", "verify-plan", epic, "--plan", planPath, "--manifest", m}, d); err != nil {
			t.Fatalf("verify-plan %s: %v", epic, err)
		}
	}
	rows := func() (out []string) {
		t.Helper()
		loaded, err := ticketspec.LoadManifest(m)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range loaded.Entries {
			out = append(out, fmt.Sprintf("%s %d %s", e.Slug, e.Slice, strings.Join(e.BlockedBy, ",")))
		}
		return out
	}

	run("mine:demo-impl-1", plan)
	run("mine:demo-impl-2", filepath.Join(dir, "two.yaml"))
	want := []string{"a 0 ", "verify-s1-part-1 1 ", "verify-s1-part-2 1 ", "verify-s1-collect 1 verify-s1-part-1,verify-s1-part-2", "verify-s2 2 "}
	if got := rows(); !slices.Equal(got, want) {
		t.Fatalf("rows = %q, want %q", got, want)
	}

	testutil.WriteFile(t, dir, "plan.yaml", "stories:\n  - story: 1\n")
	run("mine:demo-impl-1", plan)
	want = []string{"a 0 ", "verify-s2 2 ", "verify-s1 1 "}
	if got := rows(); !slices.Equal(got, want) {
		t.Fatalf("rows after a rerun = %q, want %q", got, want)
	}
}

func TestVerifyPlan_SplitRefusals(t *testing.T) {
	const refactor = "  - {title: One, delivers: x, refactor: true, epic: demo-impl-1}\n" +
		"  - {title: Two, delivers: y, stories: [\"1\"], epic: demo-impl-2}\n"
	for _, tc := range []struct{ name, records, epic, want string }{
		{"story of another Slice", splitRecords, "demo-impl-2", "story 1 is a story of Slice mine:demo-impl-1, not of mine:demo-impl-2"},
		{"pure refactor", refactor, "demo-impl-1", "mine:demo-impl-1 is a pure refactor, so it gets no verify ticket"},
		{"command address", splitRecords, "demo-impl", "run verify-plan for each of demo-impl-1, demo-impl-2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, project, _, plan, _ := verifyRepo(t, "stories:\n  - story: 1\n")
			m := plannedDesign(t, project, tc.records)
			before := readManifestFile(t, m)
			err := execute(t, []string{"tickets", "verify-plan", "mine:" + tc.epic, "--plan", plan, "--manifest", m}, d)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
			if after := readManifestFile(t, m); after != before {
				t.Errorf("manifest changed:\n%s", after)
			}
		})
	}
}

func TestVerifyPlan_CommandAddressNamesTheOnePlannedSlice(t *testing.T) {
	d, project, _, plan, _ := verifyRepo(t, "stories:\n  - story: 1\n")
	plannedDesign(t, project, "  - {epic: demo-impl-1}\n")
	err := execute(t, []string{"tickets", "verify-plan", "mine:demo-impl", "--plan", plan}, d)
	if err == nil || !strings.Contains(err.Error(), "run verify-plan for demo-impl-1") {
		t.Errorf("err = %v, want a refusal naming demo-impl-1", err)
	}
}

func TestVerifyPlan_OneSliceKeepsTheEntryNames(t *testing.T) {
	d, project, _, plan, _ := verifyRepo(t, "stories:\n  - story: 1\n")
	m := plannedDesign(t, project, "  - {epic: demo-impl-1}\n")
	if err := execute(t, []string{"tickets", "verify-plan", "mine:demo-impl-1", "--plan", plan, "--manifest", m}, d); err != nil {
		t.Fatalf("verify-plan: %v", err)
	}
	got := readManifestFile(t, m)
	wantLines(t, got, "slug: verify\n")
	wantNoLines(t, got, "slice: ")
}

func TestVerifyPlan_UncoveredMockLinesAreRefused(t *testing.T) {
	d, project, dir, plan, _ := verifyRepo(t, "scenario: demo\nstories:\n  - story: 1\n    cli_checks: 1\n")
	writeDemoSpec(t, d, verifySpec)
	m := filepath.Join(dir, "verify.yaml")
	err := execute(t, []string{"tickets", "verify-plan", "mine:demo-impl", "--plan", plan, "--manifest", m}, d)
	if err == nil {
		t.Fatal("err = nil, want a refusal naming the uncovered lines")
	}
	wantLines(t, err.Error(), calmLine, busyLine, "mock_states")
	for _, p := range []string{m, filepath.Join(dir, "verify-body-verify.md"), filepath.Join(project, "demo", "verify-plans", "demo-impl.yaml")} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s written despite the refusal (stat: %v)", p, err)
		}
	}
}

// Seams 2 and 3:the copy is word for word after publish, {{commit}} is not
// stamped, implement and verify tickets publish in one call, and ensure-verify
// adds nothing.
func TestVerifyPlan_PublishesWithImplementTickets(t *testing.T) {
	d, project, _, plan, manifest := verifyRepo(t, smallPlan)
	writeDemoSpec(t, d, calmSpec)
	if err := execute(t, []string{"tickets", "verify-plan", "mine:demo-impl", "--plan", plan, "--manifest", manifest}, d); err != nil {
		t.Fatalf("verify-plan: %v", err)
	}
	// The verify ticket's Mock states names this file, and publish refuses a missing one.
	mock := filepath.Join(project, "demo", "mocks", "01.html")
	if err := os.MkdirAll(filepath.Dir(mock), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mock, []byte("<html></html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := execute(t, []string{"tickets", "publish", "mine:demo-impl", "--manifest", manifest, "--allow-check-misses"}, d); err != nil {
		t.Fatalf("publish: %v", err)
	}
	names := strings.Join(issueNames(t, project, "demo-impl"), " ")
	if names != "01-a.md 02-b.md 03-c.md 04-verify.md" {
		t.Fatalf("issues = %s", names)
	}
	raw := readManifestFile(t, filepath.Join(project, "demo-impl", "issues", "04-verify.md"))
	want := "1. Run `echo {{b}}` and check `{{commit}}` is kept."
	if !strings.Contains(raw, want) {
		t.Errorf("verify ticket lacks the word-for-word entry:\n%s", raw)
	}
	if err := execute(t, []string{"tickets", "ensure-verify", "mine:demo-impl"}, d); err != nil {
		t.Fatalf("ensure-verify: %v", err)
	}
	if got := strings.Join(issueNames(t, project, "demo-impl"), " "); got != names {
		t.Errorf("ensure-verify changed issues: %s", got)
	}
}
