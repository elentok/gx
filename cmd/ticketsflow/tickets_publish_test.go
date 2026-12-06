package ticketsflow

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/slices"
	"github.com/elentok/gx/tickets/ticketspec"
)

// shapeSections are the sections an implement ticket needs to pass the publish checks.
const shapeSections = "\n## Test seams\n\nnone — covered elsewhere\n\n## Where to look\n\nnowhere\n"

// setupPublish is project "mine" with a manifest of three tickets (b waits on a,
// c on b) and their body files in a temp dir.
func setupPublish(t *testing.T) (d Deps, project, manifest string) {
	t.Helper()
	cwd, project := setupEpicAddProject(t)
	d = Deps{Env: cmdbase.Env{Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}, Getwd: func() (string, error) { return cwd, nil }, Env: envFor(t)}, CommandTree: fakeTree}
	dir := t.TempDir()
	for _, n := range []string{"a", "b", "c"} {
		writeTicketFile(t, filepath.Join(dir, n+".md"), "# "+n+"\n\nsee {{a}}\n"+shapeSections)
	}
	manifest = writeManifest(t, dir, `- slug: a
  type: implement
  expected_context_window: 40000
  body: a.md
- slug: b
  type: implement
  blocked_by: [a]
  body: b.md
- slug: c
  type: implement
  blocked_by: [b]
  body: c.md
`)
	return d, project, manifest
}

func writeManifest(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, "manifest.yaml")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func publishOut(d Deps) string { return d.Stdout.(*bytes.Buffer).String() }

// mustPublish publishes the manifest into mine:e and fails the test on error.
func mustPublish(t *testing.T, d Deps, manifest string, extra ...string) {
	t.Helper()
	if err := execute(t, append([]string{"tickets", "publish", "mine:e", "--manifest", manifest}, extra...), d); err != nil {
		t.Fatalf("publish: %v\n%s", err, publishOut(d))
	}
}

func noEpic(t *testing.T, project string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(project, "e")); !os.IsNotExist(err) {
		t.Errorf("epic left behind: %v", err)
	}
}

// existingEpic gives project an open loop epic "e" holding ticket 01-old.
func existingEpic(t *testing.T, project string) {
	t.Helper()
	writeEpicTicket(t, project, "e", "01-old.md", ticketFrontmatter("01", ""))
	if err := os.WriteFile(filepath.Join(project, "e", "ticket.md"), []byte("---\nkind: loop\nstatus: open\n---\n\n# e\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func issueNames(t *testing.T, project, epic string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(project, epic, "issues"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestPublishCreatesDraftLoopEpicAndOpensTickets(t *testing.T) {
	d, project, manifest := setupPublish(t)

	mustPublish(t, d, manifest)
	out := publishOut(d)
	for _, want := range []string{"a  ", "mine:e/01", "mine:e/02", "mine:e/03", "40000"} {
		if !strings.Contains(out, want) {
			t.Errorf("table missing %q:\n%s", want, out)
		}
	}
	md, _ := os.ReadFile(filepath.Join(project, "e", "ticket.md"))
	if !strings.Contains(string(md), "kind: loop") || !strings.Contains(string(md), "status: draft") {
		t.Errorf("epic ticket.md:\n%s", md)
	}
	raw, err := os.ReadFile(filepath.Join(project, "e", "issues", "02-b.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "status: open") || !strings.Contains(string(raw), "see 01") {
		t.Errorf("ticket 02:\n%s", raw)
	}
}

func TestPublishJSONAndDryRun(t *testing.T) {
	d, project, manifest := setupPublish(t)

	if err := execute(t, []string{"tickets", "publish", "mine:e", "--manifest", manifest, "--dry-run", "--json"}, d); err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	var rows []publishedTicket
	if err := json.Unmarshal([]byte(publishOut(d)), &rows); err != nil {
		t.Fatalf("json: %v\n%s", err, publishOut(d))
	}
	if len(rows) != 3 || rows[1].Slug != "b" || rows[1].Address != "mine:e/02" || rows[0].Window != 40000 {
		t.Errorf("rows = %+v", rows)
	}
	if _, err := os.Stat(filepath.Join(project, "e")); !os.IsNotExist(err) {
		t.Errorf("dry-run created the epic: %v", err)
	}
}

// designPublish is setupPublish with map "e" holding the manifest and bodies
// in its drafts folder, so "e-impl" publishes a Design.
func designPublish(t *testing.T) (d Deps, project, drafts string) {
	t.Helper()
	d, project, manifest := setupPublish(t)
	drafts = filepath.Join(project, "e", "drafts")
	if err := os.MkdirAll(filepath.Dir(drafts), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "e", "ticket.md"), []byte("---\nkind: map\nstatus: open\n---\n\n# e\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(drafts, os.DirFS(filepath.Dir(manifest))); err != nil {
		t.Fatal(err)
	}
	return d, project, drafts
}

func TestPublishDesignUsesDraftsManifestAndKeepsFiles(t *testing.T) {
	d, project, drafts := designPublish(t)
	// Drafted bodies need these sections; every row is handed in.
	for _, n := range []string{"a", "b", "c"} {
		writeTicketFile(t, filepath.Join(drafts, n+".md"), "# "+n+"\n\n## What to build\n\nBuild it.\n\n## Acceptance criteria\n\n- [ ] It works.\n"+shapeSections)
	}
	writeProgress(t, drafts, `{"tickets":[{"slug":"a","state":"written"},{"slug":"b","state":"written"},{"slug":"c","state":"written"}]}`)

	if err := execute(t, []string{"tickets", "publish", "mine:e-impl", "--dry-run"}, d); err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if got := issueNames(t, project, "e-impl"); len(got) != 0 {
		t.Errorf("dry-run wrote %v", got)
	}
	if err := execute(t, []string{"tickets", "publish", "mine:e-impl"}, d); err != nil {
		t.Fatalf("publish: %v\n%s", err, publishOut(d))
	}
	if got := issueNames(t, project, "e-impl"); len(got) != 3 {
		t.Errorf("published %v, want 3 tickets", got)
	}
	for _, name := range []string{"manifest.yaml", "manifest.progress.json", "a.md", "b.md", "c.md"} {
		if _, err := os.Stat(filepath.Join(drafts, name)); err != nil {
			t.Errorf("draft file gone after publish: %v", err)
		}
	}
}

func TestPublishWithoutManifestRefusals(t *testing.T) {
	d, project, _ := designPublish(t)

	for addr, want := range map[string]string{
		"mine:plain": "--manifest <manifest.yaml>",
		"mine:e":     "mine:e-impl",
	} {
		err := execute(t, []string{"tickets", "publish", addr}, d)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("publish %s: err = %v, want it to name %q", addr, err, want)
		}
	}
	if got := issueNames(t, project, "e"); len(got) != 0 {
		t.Errorf("refused publish wrote %v", got)
	}
}

func TestPublishRollback(t *testing.T) {
	for _, existing := range []bool{false, true} {
		t.Run(map[bool]string{false: "new epic", true: "existing epic"}[existing], func(t *testing.T) {
			d, project, manifest := setupPublish(t)
			if existing {
				existingEpic(t, project)
			}
			wantFiles := len(issueNames(t, project, "e"))
			writes := 0
			d.WriteFile = func(path string, data []byte, perm os.FileMode) error {
				writes++
				if writes == 3 { // the last draft
					return errors.New("disk full")
				}
				return os.WriteFile(path, data, perm)
			}
			if err := execute(t, []string{"tickets", "publish", "mine:e", "--manifest", manifest}, d); err == nil {
				t.Fatalf("existing=%v: publish succeeded despite the fault", existing)
			}
			if got := len(issueNames(t, project, "e")); got != wantFiles {
				t.Errorf("existing=%v: %d issue files after rollback, want %d", existing, got, wantFiles)
			}
			if _, err := os.Stat(filepath.Join(project, "e")); existing == os.IsNotExist(err) {
				t.Errorf("existing=%v: epic dir presence wrong after rollback (err=%v)", existing, err)
			}

			d.WriteFile = nil
			d.Stdout = &bytes.Buffer{}
			if err := execute(t, []string{"tickets", "publish", "mine:e", "--manifest", manifest, "--json"}, d); err != nil {
				t.Fatalf("existing=%v: retry: %v", existing, err)
			}
			var rows []publishedTicket
			if err := json.Unmarshal([]byte(publishOut(d)), &rows); err != nil {
				t.Fatal(err)
			}
			if first := map[bool]string{false: "mine:e/01", true: "mine:e/02"}[existing]; rows[0].Address != first {
				t.Errorf("existing=%v: retry first address = %s, want %s", existing, rows[0].Address, first)
			}
		})
	}
}

func TestPublishRollbackWhenOpeningFails(t *testing.T) {
	d, project, manifest := setupPublish(t)
	writes := 0
	d.WriteFile = func(path string, data []byte, perm os.FileMode) error {
		writes++
		if writes == 6 { // the last open
			return errors.New("disk full")
		}
		return os.WriteFile(path, data, perm)
	}
	if err := execute(t, []string{"tickets", "publish", "mine:e", "--manifest", manifest}, d); err == nil {
		t.Fatal("publish succeeded despite the fault")
	}
	noEpic(t, project)
}

func addMapDesign(t *testing.T, d Deps) {
	t.Helper()
	cwd, _ := d.Getwd()
	if err := runTicketsEpicAdd(config.DirsFrom(envFor(t)), cwd, "mine:m", "map", "open", "", io.Discard); err != nil {
		t.Fatal(err)
	}
}

func designSlices(project string) []slices.Entry {
	return tickets.LoadEpicTicketMD(filepath.Join(project, "m")).Slices
}

func TestPublishIntoNewFirstSliceAppendsTheEntry(t *testing.T) {
	d, project, manifest := setupPublish(t)
	addMapDesign(t, d)
	if err := execute(t, []string{"tickets", "publish", "mine:m-impl", "--manifest", manifest}, d); err != nil {
		t.Fatalf("publish: %v\n%s", err, publishOut(d))
	}
	if want := []slices.Entry{{Epic: "m-impl", Branch: "m-impl"}}; !reflect.DeepEqual(designSlices(project), want) {
		t.Errorf("Slices = %+v, want %+v", designSlices(project), want)
	}
	// A second publish into the now-existing epic appends nothing.
	if err := execute(t, []string{"tickets", "publish", "mine:m-impl", "--manifest", manifest}, d); err != nil {
		t.Fatalf("second publish: %v", err)
	}
	if got := designSlices(project); len(got) != 1 {
		t.Errorf("second publish changed the list: %+v", got)
	}
}

func TestPublishRollbackRemovesTheSliceEntry(t *testing.T) {
	d, project, manifest := setupPublish(t)
	addMapDesign(t, d)
	writes := 0
	d.WriteFile = func(path string, data []byte, perm os.FileMode) error {
		writes++
		if writes == 3 { // the last draft
			return errors.New("disk full")
		}
		return os.WriteFile(path, data, perm)
	}
	if err := execute(t, []string{"tickets", "publish", "mine:m-impl", "--manifest", manifest}, d); err == nil {
		t.Fatal("publish succeeded despite the fault")
	}
	if _, err := os.Stat(filepath.Join(project, "m-impl")); !os.IsNotExist(err) {
		t.Errorf("epic left behind: %v", err)
	}
	if got := designSlices(project); len(got) != 0 {
		t.Errorf("entry left behind: %+v", got)
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestPublishRollbackWhenPrintingFails(t *testing.T) {
	d, project, manifest := setupPublish(t)
	existingEpic(t, project)
	d.Stdout = brokenWriter{}
	// --json keeps the lint report off the broken stdout.
	d.Stderr = &bytes.Buffer{}
	if err := execute(t, []string{"tickets", "publish", "mine:e", "--manifest", manifest, "--json"}, d); err == nil {
		t.Fatal("publish succeeded despite the fault")
	}
	if got := issueNames(t, project, "e"); len(got) != 1 {
		t.Errorf("issue files after rollback = %v, want only the old one", got)
	}
}

func TestPublishOpensOnce(t *testing.T) {
	d, _, manifest := setupPublish(t)
	var statuses []string
	d.WriteFile = func(path string, data []byte, perm os.FileMode) error {
		status := "draft"
		if strings.Contains(string(data), "status: open") {
			status = "open"
		}
		statuses = append(statuses, status)
		return os.WriteFile(path, data, perm)
	}
	mustPublish(t, d, manifest)
	if got := strings.Join(statuses, " "); got != "draft draft draft open open open" {
		t.Errorf("write order = %s, want all drafts then all opens", got)
	}
}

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
// a (from fromA) and b (from fromB); an empty from omits the field.
func promoteFixture(t *testing.T, fromA, fromB string) (d Deps, project, manifest string) {
	t.Helper()
	return groupFixture(t, groupEntry{slug: "a", from: fromA}, groupEntry{slug: "b", from: fromB})
}

func archivedFollowUp(t *testing.T, project, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(project, "follow-ups-archived", "issues", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestPublishFromStringAndListArchivesAsPromoted(t *testing.T) {
	d, project, manifest := promoteFixture(t, "follow-ups/01", "[follow-ups/02, mine:follow-ups/03]")
	mustPublish(t, d, manifest)
	for name, want := range map[string]string{"01-f.md": "mine:e/01", "02-f.md": "mine:e/02", "03-f.md": "mine:e/02"} {
		raw := archivedFollowUp(t, project, name)
		for _, w := range []string{"reason: promoted", "note: promoted to " + want} {
			if !strings.Contains(raw, w) {
				t.Errorf("%s missing %q:\n%s", name, w, raw)
			}
		}
	}
	if raw, _ := os.ReadFile(filepath.Join(project, "e", "issues", "01-a.md")); !strings.Contains(string(raw), "original_address: mine:follow-ups/01") {
		t.Errorf("a's original_address:\n%s", raw)
	}
	raw, _ := os.ReadFile(filepath.Join(project, "e", "issues", "02-b.md"))
	if !strings.Contains(string(raw), "mine:follow-ups/02") || !strings.Contains(string(raw), "mine:follow-ups/03") {
		t.Errorf("b's original_address list:\n%s", raw)
	}
}

func TestPublishInvalidFromWritesNothing(t *testing.T) {
	for name, from := range map[string]string{
		"archived":      "follow-ups-archived/01",
		"other project": "theirs:follow-ups/01",
		"missing":       "follow-ups/09",
	} {
		t.Run(name, func(t *testing.T) {
			d, project, manifest := promoteFixture(t, "follow-ups/01", from)
			if err := execute(t, []string{"tickets", "publish", "mine:e", "--manifest", manifest}, d); err == nil {
				t.Fatal("want an error")
			}
			if names := issueNames(t, project, "e"); len(names) != 0 {
				t.Errorf("wrote %v", names)
			}
			if got := issueNames(t, project, "follow-ups"); len(got) != 3 {
				t.Errorf("follow-ups = %v, want all 3 still there", got)
			}
		})
	}
}

func TestPublishArchiveFailureNamesFollowUpAndKeepsTickets(t *testing.T) {
	d, project, manifest := promoteFixture(t, "follow-ups/01", "")
	d.CloseFollowUp = func(addr, reason, note string, w io.Writer) error { return errors.New("boom") }
	err := execute(t, []string{"tickets", "publish", "mine:e", "--manifest", manifest}, d)
	if err == nil || !strings.Contains(err.Error(), "mine:follow-ups/01") {
		t.Fatalf("err = %v, want one naming mine:follow-ups/01", err)
	}
	if got := strings.Join(issueNames(t, project, "e"), " "); got != "01-a.md 02-b.md" {
		t.Errorf("issues = %s, want the tickets kept", got)
	}
}

func TestPublishWithoutPromotionsClosesNoFollowUps(t *testing.T) {
	d, _, manifest := setupPublish(t)
	d.CloseFollowUp = func(addr, reason, note string, w io.Writer) error {
		t.Errorf("CloseFollowUp called for %s", addr)
		return nil
	}
	mustPublish(t, d, manifest)
}

func TestPublishTicketsReturnsArchiveStepOnlyForRealRun(t *testing.T) {
	var closed []string
	run := func(dryRun bool) func() error {
		d, _, manifest := promoteFixture(t, "follow-ups/01", "")
		d.CloseFollowUp = func(addr, reason, note string, w io.Writer) error {
			closed = append(closed, addr)
			return nil
		}
		archive, err := d.publishTickets("mine:e", manifest, publishOptions{DryRun: dryRun}, io.Discard)
		if err != nil {
			t.Fatalf("publishTickets(dryRun=%v): %v", dryRun, err)
		}
		return archive
	}
	if run(true) != nil {
		t.Error("dry run returned an archive function")
	}
	archive := run(false)
	if archive == nil {
		t.Fatal("real run returned no archive function")
	}
	if len(closed) != 0 {
		t.Fatalf("closed %v before archive ran", closed)
	}
	if err := archive(); err != nil {
		t.Fatal(err)
	}
	if len(closed) != 1 || closed[0] != "mine:follow-ups/01" {
		t.Errorf("closed = %v, want [mine:follow-ups/01]", closed)
	}
}

func TestPublishSecondRunSameDayJoinsExistingEpic(t *testing.T) {
	d, project, manifest := promoteFixture(t, "follow-ups/01", "follow-ups/02")
	epic := "mine:follow-ups-2026-11-12"
	if err := execute(t, []string{"tickets", "publish", epic, "--manifest", manifest}, d); err != nil {
		t.Fatal(err)
	}
	second := entriesManifest(t, []groupEntry{{slug: "c", from: "follow-ups/03"}})
	if err := execute(t, []string{"tickets", "publish", epic, "--manifest", second}, d); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(issueNames(t, project, "follow-ups-2026-11-12"), " "); got != "01-a.md 02-b.md 03-c.md" {
		t.Errorf("issues = %s", got)
	}
}

// blockedByRE matches the blocked_by frontmatter key and its list items.
var blockedByRE = regexp.MustCompile(`(?m)^blocked_by:.*(\n\s*- .*)*`)

// groupEntry is one manifest ticket of groupFixture.
type groupEntry struct{ slug, window, blockedBy, from string }

// groupCriteria is an Acceptance criteria section with one group per address
// of a manifest `from:` value ("a" or "[a, b]").
func groupCriteria(from string) string {
	var b strings.Builder
	b.WriteString("\n## Acceptance criteria\n")
	for addr := range strings.SplitSeq(strings.Trim(from, "[]"), ",") {
		if addr = strings.TrimSpace(addr); addr != "" {
			fmt.Fprintf(&b, "\n### From %s\n\n- [ ] done\n", addr)
		}
	}
	return b.String()
}

// groupFixture is open follow-ups 01..03 and a manifest of implement tickets.
func groupFixture(t *testing.T, entries ...groupEntry) (d Deps, project, manifest string) {
	t.Helper()
	d, project, _ = setupPublish(t)
	seedFollowUps(t, project)
	return d, project, entriesManifest(t, entries)
}

// seedFollowUps adds open follow-ups 01..03 to the project.
func seedFollowUps(t *testing.T, project string) {
	t.Helper()
	for _, id := range []string{"01", "02", "03"} {
		writeEpicTicket(t, project, "follow-ups", id+"-f.md",
			"---\nid: \""+id+"\"\nstatus: open\ntype: research\ncategory: bug\n---\n\n# Follow-up "+id+"\n")
	}
}

// entriesManifest writes a manifest of implement tickets, one per entry.
func entriesManifest(t *testing.T, entries []groupEntry) string {
	t.Helper()
	dir := t.TempDir()
	var m strings.Builder
	for _, e := range entries {
		writeTicketFile(t, filepath.Join(dir, e.slug+".md"), "# "+e.slug+"\n"+shapeSections+groupCriteria(e.from))
		fmt.Fprintf(&m, "- slug: %s\n  type: implement\n  body: %s.md\n", e.slug, e.slug)
		if e.from != "" {
			fmt.Fprintf(&m, "  from: %s\n", e.from)
		}
		if e.window != "" {
			fmt.Fprintf(&m, "  expected_context_window: %s\n", e.window)
		}
		if e.blockedBy != "" {
			fmt.Fprintf(&m, "  blocked_by: %s\n", e.blockedBy)
		}
	}
	return writeManifest(t, dir, m.String())
}

func TestPublishGroupOpensOneTicketWithUnionBlockedBy(t *testing.T) {
	// Members 01 and 02 chain behind two different tickets; the group ticket
	// carries both edges.
	d, project, manifest := groupFixture(t,
		groupEntry{"dep1", "", "", "follow-ups/03"},
		groupEntry{"dep2", "", "", ""},
		groupEntry{"g", "20000", "[dep1, dep2]", "[follow-ups/01, follow-ups/02]"},
	)
	mustPublish(t, d, manifest)
	if got := strings.Join(issueNames(t, project, "e"), " "); got != "01-dep1.md 02-dep2.md 03-g.md" {
		t.Fatalf("issues = %s, want one ticket for the group", got)
	}
	raw, _ := os.ReadFile(filepath.Join(project, "e", "issues", "03-g.md"))
	if !strings.Contains(string(raw), "mine:follow-ups/02") {
		t.Errorf("group ticket lacks its members:\n%s", raw)
	}
	if edges := string(blockedByRE.Find(raw)); !strings.Contains(edges, "01") || !strings.Contains(edges, "02") {
		t.Errorf("group ticket blocked_by is not the union of 01 and 02:\n%s", raw)
	}
	// Archiving renumbers, so find each follow-up by its title.
	want := map[string]string{"# Follow-up 01": "mine:e/03", "# Follow-up 02": "mine:e/03", "# Follow-up 03": "mine:e/01"}
	for _, name := range issueNames(t, project, "follow-ups-archived") {
		raw := archivedFollowUp(t, project, name)
		for title, addr := range want {
			if strings.Contains(raw, title) {
				if !strings.Contains(raw, "note: promoted to "+addr) {
					t.Errorf("%s want note promoted to %s:\n%s", title, addr, raw)
				}
				delete(want, title)
			}
		}
	}
	if len(want) != 0 {
		t.Errorf("follow-ups not archived: %v", want)
	}
}

func TestPublishGroupMissingCriteriaGroupIsRefused(t *testing.T) {
	d, project, manifest := groupFixture(t,
		groupEntry{"g", "", "", "[follow-ups/01, follow-ups/02]"},
		groupEntry{"single", "", "", "follow-ups/03"},
	)
	// The group body drops follow-ups/02's group; the single entry keeps a plain body.
	dir := filepath.Dir(manifest)
	writeTicketFile(t, filepath.Join(dir, "g.md"), "# g\n"+shapeSections+groupCriteria("follow-ups/01"))
	writeTicketFile(t, filepath.Join(dir, "single.md"), "# single\n"+shapeSections)
	err := execute(t, []string{"tickets", "publish", "mine:e", "--manifest", manifest}, d)
	if err == nil || !strings.Contains(err.Error(), "g:") || !strings.Contains(err.Error(), "follow-ups/02") {
		t.Fatalf("err = %v, want a refusal naming g and follow-ups/02", err)
	}
	if strings.Contains(err.Error(), "single") {
		t.Errorf("single-from entry was refused: %v", err)
	}
	if names := issueNames(t, project, "e"); len(names) != 0 {
		t.Errorf("wrote %v", names)
	}
}

func TestPublishGroupSplitChainsAndOverCapIsRefused(t *testing.T) {
	t.Run("split halves chain by blocked_by", func(t *testing.T) {
		d, project, manifest := groupFixture(t,
			groupEntry{"g1", "30000", "", "[follow-ups/01, follow-ups/02]"},
			groupEntry{"g2", "30000", "[g1]", "follow-ups/03"},
		)
		mustPublish(t, d, manifest)
		raw, _ := os.ReadFile(filepath.Join(project, "e", "issues", "02-g2.md"))
		if !strings.Contains(string(blockedByRE.Find(raw)), "01") {
			t.Errorf("g2 does not wait on g1:\n%s", raw)
		}
	})
	t.Run("group past the cap writes nothing", func(t *testing.T) {
		d, project, manifest := groupFixture(t,
			groupEntry{"g", fmt.Sprint(ticketspec.SplitLimitTokens + 1), "", "[follow-ups/01, follow-ups/02]"},
		)
		err := execute(t, []string{"tickets", "publish", "mine:e", "--manifest", manifest}, d)
		if err == nil || !strings.Contains(err.Error(), "split limit") {
			t.Fatalf("err = %v, want a split-limit refusal", err)
		}
		if names := issueNames(t, project, "e"); len(names) != 0 {
			t.Errorf("wrote %v", names)
		}
		if got := issueNames(t, project, "follow-ups"); len(got) != 3 {
			t.Errorf("follow-ups = %v, want all 3 still there", got)
		}
	})
}
