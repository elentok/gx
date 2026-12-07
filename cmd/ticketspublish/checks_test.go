package ticketspublish

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/tickets/ticketspec"
)

func TestPublishInvalidTicketPrintsOnlyThatAndWritesNothing(t *testing.T) {
	d, project, manifest := setupPublish(t)
	raw, _ := os.ReadFile(manifest)
	if err := os.WriteFile(manifest, []byte(strings.Replace(string(raw), "type: implement\n  blocked_by: [a]", "type: task\n  blocked_by: [a]", 1)), 0o644); err != nil {
		t.Fatal(err)
	}

	err := execute(t, []string{"tickets", "publish", "mine:e", "--manifest", manifest}, d)
	if err == nil || err.Error() != `b: unknown type "task"` {
		t.Fatalf("err = %v, want only ticket b's type failure", err)
	}
	noEpic(t, project)
}

func TestPublishManifestRefusalsWriteNothing(t *testing.T) {
	for name, content := range map[string]string{
		"cycle":         "- {slug: a, type: implement, blocked_by: [b], body: a.md}\n- {slug: b, type: implement, blocked_by: [a], body: b.md}\n",
		"unknown ref":   "- {slug: a, type: implement, body: x.md}\n",
		"duplicate":     "- {slug: a, type: implement, body: a.md}\n- {slug: a, type: implement, body: b.md}\n",
		"reserved":      "- {slug: commit, type: implement, body: a.md}\n",
		"digits only":   "- {slug: \"07\", type: implement, body: a.md}\n",
		"missing body":  "- {slug: a, type: implement, body: nope.md}\n",
		"unknown {{x}}": "- {slug: a, type: implement, body: bad.md}\n",
	} {
		t.Run(name, func(t *testing.T) {
			d, project, manifest := setupPublish(t)
			dir := filepath.Dir(manifest)
			writeTicketFile(t, filepath.Join(dir, "bad.md"), "see {{nope}}\n")
			writeManifest(t, dir, content)
			if err := execute(t, []string{"tickets", "publish", "mine:e", "--manifest", manifest}, d); err == nil {
				t.Fatal("publish succeeded")
			}
			noEpic(t, project)
		})
	}
}

func TestPublishUnorderedRefs(t *testing.T) {
	d, project, manifest := setupPublish(t)
	writeTicketFile(t, filepath.Join(filepath.Dir(manifest), "a.md"), "# a\n\nsee {{b}} and {{c}}\n"+shapeSections)

	for _, extra := range [][]string{nil, {"--dry-run"}} {
		err := execute(t, append([]string{"tickets", "publish", "mine:e", "--manifest", manifest}, extra...), d)
		if err == nil {
			t.Fatalf("%v: publish succeeded", extra)
		}
		for _, want := range []string{"a: body refers to {{b}}", "a: body refers to {{c}}", "--allow-unordered-refs"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%v: error missing %q: %v", extra, want, err)
			}
		}
		noEpic(t, project)
	}

	mustPublish(t, d, manifest, "--allow-unordered-refs")
	if got := issueNames(t, project, "e"); len(got) != 3 {
		t.Errorf("issues = %v, want 3", got)
	}
}

// publishLint publishes one ticket of type typ with the given body.
func publishLint(t *testing.T, typ, body string, extra ...string) (d Deps, project string, err error) {
	t.Helper()
	d, project, manifest := setupPublish(t)
	dir := filepath.Dir(manifest)
	writeTicketFile(t, filepath.Join(dir, "a.md"), "# a\n\n"+body+"\n"+shapeSections)
	writeManifest(t, dir, "- {slug: a, type: "+typ+", body: a.md}\n")
	err = execute(t, append([]string{"tickets", "publish", "mine:e", "--manifest", manifest}, extra...), d)
	return d, project, err
}

func TestPublishClaimMissRefusesAndWritesNothing(t *testing.T) {
	d, project, err := publishLint(t, "implement", "see `docs/nowhere.md`")
	var ee *cmdbase.ExitError
	if !errors.As(err, &ee) || ee.Code != 1 {
		t.Fatalf("err = %v, want exit 1", err)
	}
	if out := publishOut(d); !strings.Contains(out, "miss: a: docs/nowhere.md") || strings.Contains(out, "SLUG") {
		t.Errorf("output:\n%s", out)
	}
	noEpic(t, project)
}

func TestPublishAllowClaimMisses(t *testing.T) {
	d, project, err := publishLint(t, "implement", "see `docs/nowhere.md`", "--allow-claim-misses")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	out := publishOut(d)
	if i, j := strings.Index(out, "miss: a:"), strings.Index(out, "SLUG"); i < 0 || j < i {
		t.Errorf("lint output must print before the table:\n%s", out)
	}
	if got := strings.Join(issueNames(t, project, "e"), " "); got != "01-a.md" {
		t.Errorf("issues = %s", got)
	}
}

func TestPublishDryRunPrintsLintAndRefuses(t *testing.T) {
	d, _, err := publishLint(t, "implement", "see `docs/nowhere.md`", "--dry-run")
	if err == nil || !strings.Contains(publishOut(d), "miss: a:") {
		t.Errorf("err = %v, out:\n%s", err, publishOut(d))
	}
}

func TestPublishVerifyMissIsAWarning(t *testing.T) {
	d, _, err := publishLint(t, "verify", "see `docs/nowhere.md`")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if !strings.Contains(publishOut(d), "warning: a: docs/nowhere.md") {
		t.Errorf("output:\n%s", publishOut(d))
	}
}

func TestPublishPlannedNameDoesNotRefuse(t *testing.T) {
	d, project, manifest := setupPublish(t)
	dir := filepath.Dir(manifest)
	writeTicketFile(t, filepath.Join(dir, "a.md"), "# a\n\n## What to build\n\nAdd `docs/nowhere.md`.\n"+shapeSections)
	writeTicketFile(t, filepath.Join(dir, "b.md"), "# b\n\n## Test seams\n\nuse `docs/nowhere.md`\n\n## Where to look\n\nnowhere\n")
	writeManifest(t, dir, "- {slug: a, type: implement, body: a.md}\n- {slug: b, type: implement, blocked_by: [a], body: b.md}\n")
	mustPublish(t, d, manifest)
	if got := strings.Join(issueNames(t, project, "e"), " "); got != "01-a.md 02-b.md" {
		t.Errorf("issues = %s", got)
	}
}

// publishHandIn publishes one drafted ticket "a" whose progress row is state,
// as `draft submit` leaves it. criteria is its Acceptance criteria section.
func publishHandIn(t *testing.T, state, criteria string, extra ...string) (d Deps, project string, err error) {
	t.Helper()
	d, project, manifest := setupPublish(t)
	dir := filepath.Dir(manifest)
	writeTicketFile(t, filepath.Join(dir, "a.md"), "# a\n\nsee `docs/nowhere.md`\n\n## What to build\n\nBuild a.\n\n## Acceptance criteria\n\n"+criteria+"\n"+shapeSections)
	writeManifest(t, dir, "- {slug: a, type: implement, body: a.md}\n")
	writeProgress(t, dir, `{"tickets":[{"slug":"a","state":"`+state+`"}]}`)
	err = execute(t, append([]string{"tickets", "publish", "mine:e", "--manifest", manifest}, extra...), d)
	return d, project, err
}

// writeProgress writes the progress file of dir's manifest.yaml.
func writeProgress(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "manifest.progress.json"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPublishHandInGate(t *testing.T) {
	const criteria = "- [ ] a works."
	for name, tc := range map[string]struct {
		state, criteria string
		extra           []string
	}{
		"refused":                          {"refused", criteria, []string{"--dry-run"}},
		"waiting":                          {"waiting", criteria, []string{"--dry-run"}},
		"waiting with allow-claim-misses":  {"waiting", criteria, []string{"--allow-claim-misses"}},
		"refused for more than the claims": {"refused", "", []string{"--allow-claim-misses"}},
	} {
		t.Run(name, func(t *testing.T) {
			d, project, err := publishHandIn(t, tc.state, tc.criteria, tc.extra...)
			if err == nil || !strings.Contains(err.Error(), "a: "+tc.state+"; hand it in") {
				t.Fatalf("err = %v, want the gate to name a", err)
			}
			if out := publishOut(d); strings.Contains(out, "SLUG") {
				t.Errorf("refused publish printed a table:\n%s", out)
			}
			noEpic(t, project)
		})
	}
}

func TestPublishAllowClaimMissesPassesClaimRefusedTicket(t *testing.T) {
	_, project, err := publishHandIn(t, "refused", "- [ ] a works.", "--allow-claim-misses")
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if got := strings.Join(issueNames(t, project, "e"), " "); got != "01-a.md" {
		t.Errorf("issues = %s", got)
	}
}

// publishShape publishes one ticket whose body is exactly body.
func publishShape(t *testing.T, typ string, window int, body string, extra ...string) (d Deps, project string, err error) {
	t.Helper()
	d, project, manifest := setupPublish(t)
	dir := filepath.Dir(manifest)
	writeTicketFile(t, filepath.Join(dir, "a.md"), "# a\n\n"+body)
	writeManifest(t, dir, fmt.Sprintf("- {slug: a, type: %s, expected_context_window: %d, body: a.md}\n", typ, window))
	err = execute(t, append([]string{"tickets", "publish", "mine:e", "--manifest", manifest}, extra...), d)
	return d, project, err
}

func TestPublishShapeChecks(t *testing.T) {
	const where = "\n## Where to look\n\nhere\n"
	cases := []struct {
		name    string
		typ     string
		window  int
		body    string
		wantErr string // empty: publish passes
	}{
		{"no test seams", "implement", 1000, where, "a: no ## Test seams"},
		{"empty test seams", "implement", 1000, "\n## Test seams\n\n\n## Where to look\n\nhere\n", "a: ## Test seams is empty"},
		{"none with reason", "implement", 1000, "\n## Test seams\n\nnone — pure docs\n" + where, ""},
		{"bare none", "implement", 1000, "\n## Test seams\n\nnone\n" + where, ""},
		{"no where to look", "implement", 1000, "\n## Test seams\n\nnone\n", "a: no ## Where to look"},
		{"over the limit", "implement", ticketspec.SplitLimitTokens + 1, "\n## Test seams\n\nnone\n" + where, fmt.Sprintf("split limit %d", ticketspec.SplitLimitTokens)},
		{"verify exempt from sections", "verify", 1000, "nothing\n", ""},
		{"research exempt from sections", "research", 1000, "nothing\n", ""},
		{"verify exempt from the cap", "verify", ticketspec.SplitLimitTokens + 1, "nothing\n", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, project, err := publishShape(t, tc.typ, tc.window, tc.body)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("publish: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.wantErr)
			}
			noEpic(t, project)
		})
	}
}

func TestPublishFileOverlap(t *testing.T) {
	const body = "\n## Test seams\n\nnone — covered elsewhere\n\n## Where to look\n\n`docs/shared.md`\n"
	d, project, manifest := setupPublish(t)
	dir := filepath.Dir(manifest)
	writeTicketFile(t, filepath.Join(dir, "a.md"), "# a\n"+body)
	writeManifest(t, dir, "- {slug: a, type: implement, body: a.md}\n- {slug: b, type: implement, body: a.md}\n")
	publish := func(extra ...string) error {
		// The claim lint would refuse the file no checkout has.
		args := []string{"tickets", "publish", "mine:e", "--manifest", manifest, "--allow-claim-misses"}
		return execute(t, append(args, extra...), d)
	}
	refused := func(pair string, extra ...string) {
		if err := publish(extra...); err == nil || !strings.Contains(err.Error(), pair+" both name docs/shared.md") {
			t.Errorf("%v: err = %v, want %s refused", extra, err, pair)
		}
	}
	for _, extra := range [][]string{nil, {"--dry-run"}, {"--allow-check-misses"}} {
		refused("a and b", extra...)
		noEpic(t, project)
	}

	existingEpic(t, project)
	writeEpicTicket(t, project, "e", "01-old.md", ticketFrontmatter("01", "")+body)
	writeManifest(t, dir, "- {slug: a, type: implement, body: a.md}\n")
	refused("01 and a")
	if err := publish("--allow-file-overlap"); err != nil {
		t.Fatalf("override: %v", err)
	}
	writeManifest(t, dir, "- {slug: b, type: implement, blocked_by: [\"01\", \"02\"], body: a.md}\n")
	if err := publish(); err != nil {
		t.Errorf("chained to the existing tickets: %v", err)
	}
	// The refused run wrote nothing, so the override got ID 02.
	if got := strings.Join(issueNames(t, project, "e"), " "); got != "01-old.md 02-a.md 03-b.md" {
		t.Errorf("issues = %s", got)
	}
}

func TestPublishMockCheckPaths(t *testing.T) {
	const body = shapeSections + "\n## Mock check\n\n- $(gx tickets root)/e/mocks/01.html, calm\n"
	for _, extra := range [][]string{nil, {"--dry-run"}, {"--allow-check-misses", "--allow-claim-misses"}} {
		_, project, err := publishShape(t, "implement", 1000, body, extra...)
		want := "a: ## Mock check names a missing mock " + filepath.Join(project, "e", "mocks", "01.html")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: err = %v, want it to contain %q", extra, err, want)
		}
		noEpic(t, project)
	}

	d, project, manifest := setupPublish(t)
	existingEpic(t, project)
	if err := os.Mkdir(filepath.Join(project, "e", "mocks"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTicketFile(t, filepath.Join(project, "e", "mocks", "01.html"), "<html></html>")
	writeTicketFile(t, filepath.Join(filepath.Dir(manifest), "a.md"), "# a\n"+body)
	mustPublish(t, d, manifest)
}

func TestPublishAllowFlagsAreIndependent(t *testing.T) {
	// A shape miss (no Test seams) and a claim miss together.
	body := "see `docs/nowhere.md`\n\n## Where to look\n\nhere\n"
	if _, _, err := publishShape(t, "implement", 1000, body, "--allow-check-misses"); err == nil {
		t.Error("--allow-check-misses overrode a claim miss")
	}
	if _, _, err := publishShape(t, "implement", 1000, body, "--allow-claim-misses"); err == nil {
		t.Error("--allow-claim-misses overrode a check miss")
	}
	if _, _, err := publishShape(t, "implement", 1000, body, "--allow-check-misses", "--allow-claim-misses"); err != nil {
		t.Errorf("both flags: %v", err)
	}
	if _, _, err := publishShape(t, "implement", ticketspec.SplitLimitTokens+1, "\n## Test seams\n\nnone\n\n## Where to look\n\nx\n", "--allow-check-misses"); err != nil {
		t.Errorf("--allow-check-misses over the cap: %v", err)
	}
}

func TestPublishBundledAdvisory(t *testing.T) {
	section := func(criteria int, files int, extra string) string {
		var b strings.Builder
		b.WriteString("\n## Test seams\n\nnone\n\n## Where to look\n\n")
		for i := range files {
			fmt.Fprintf(&b, "- `docs/f%d.md`\n", i)
		}
		b.WriteString("\n## Acceptance criteria\n\n")
		for i := range criteria {
			fmt.Fprintf(&b, "- [ ] criterion %d\n", i)
		}
		b.WriteString(extra)
		return b.String()
	}
	cases := []struct {
		name  string
		body  string
		extra []string
		want  bool
	}{
		{"5 and 5", section(5, 5, ""), nil, true},
		{"5 and 5 dry run", section(5, 5, ""), []string{"--dry-run"}, true},
		{"4 criteria", section(4, 5, ""), nil, false},
		{"4 files", section(5, 4, ""), nil, false},
		{"boilerplate not counted", section(4, 5, "- [ ] Tests pass.\n- [ ] `make verify` is green\n"), nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, _, err := publishShape(t, "implement", 1000, tc.body, append([]string{"--allow-claim-misses"}, tc.extra...)...)
			if err != nil {
				t.Fatalf("publish: %v\n%s", err, publishOut(d))
			}
			out := publishOut(d)
			if got := strings.Contains(out, "consider splitting"); got != tc.want {
				t.Fatalf("advisory printed = %v, want %v:\n%s", got, tc.want, out)
			}
			if tc.want && !strings.Contains(out, "a: 5 acceptance criteria and 5 files") {
				t.Errorf("advisory lacks slug and counts:\n%s", out)
			}
		})
	}
}

func TestPublishStampsCommit(t *testing.T) {
	d, project, err := publishShape(t, "implement", 1000, "verified at {{commit}}, keep \\{{commit}}\n"+shapeSections)
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	cwd, _ := d.Getwd()
	out, err := exec.Command("git", "-C", cwd, "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	commit := strings.TrimSpace(string(out))
	raw, err := os.ReadFile(filepath.Join(project, "e", "issues", "01-a.md"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "verified at " + commit + ", keep {{commit}}"; !strings.Contains(string(raw), want) {
		t.Errorf("ticket want %q:\n%s", want, raw)
	}
	if !strings.Contains(publishOut(d), commit) {
		t.Errorf("lint header lacks %s:\n%s", commit, publishOut(d))
	}
}

// promoteFixture is setupPublish plus open follow-ups 01..03 and a manifest of
