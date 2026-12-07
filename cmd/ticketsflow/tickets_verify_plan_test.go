package ticketsflow

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/ticketspec"
)

const verifySpec = "## User Stories\n\n" +
	"1. As an agent, I want a, so that b.\n" +
	"2. As an agent, I want c, so that\n   d.\n" +
	"3. As an agent, I want e, so that f.\n\n" +
	"## Verification\n\n" +
	"1. Run `echo {{b}}` and check `{{commit}}` is kept.\n" +
	"2. Flow \"x\" at 1100px.\n   Second line.\n\n   After a blank line.\n" +
	"3. Run `go test`.\n\n" +
	"**Mock states** (fixture scenario `demo`)\n\n" +
	"- `$(gx tickets root)/demo/mocks/01.html`, calm, 1100px,\n  parts: top-bar.\n" +
	"- `$(gx tickets root)/demo/mocks/01.html`, busy, 1100px, parts: tray.\n\n" +
	"## Out of Scope\n\n- Nothing {{here}}.\n\n## Further Notes\n\nx\n"

const (
	smallPlan = "scenario: demo\nstories:\n  - story: 1\n    cli_checks: 1\n  - story: 2\n    mock_states: [calm]\n  - story: 3\n    skill_quotes: 1\n"
	bigPlan   = "scenario: demo\nstories:\n  - story: 1\n    web_flows: 8\n  - story: 2\n    web_flows: 8\n  - story: 3\n    web_flows: 8\n"
)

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
	if err := os.WriteFile(filepath.Join(cwd, "docs", "specs", "demo.md"), []byte(verifySpec), 0o644); err != nil {
		t.Fatal(err)
	}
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

// Seams 2 and 3:the copy is word for word after publish, {{commit}} is not
// stamped, implement and verify tickets publish in one call, and ensure-verify
// adds nothing.
func TestVerifyPlan_PublishesWithImplementTickets(t *testing.T) {
	d, project, _, plan, manifest := verifyRepo(t, smallPlan)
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
