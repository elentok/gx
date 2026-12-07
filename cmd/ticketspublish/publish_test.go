package ticketspublish

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/slices"
)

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
	cfgDirs := config.DirsFrom(envFor(t))
	projectDir, _, name, err := tickets.ResolveEpicTarget(cfgDirs, cwd, "mine:m")
	if err != nil {
		t.Fatal(err)
	}
	records, err := conversations.DirIn(cfgDirs)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := epicwrite.CreateEpic(records, projectDir, name, epicwrite.EpicFields{Kind: "map", Status: "open"}, ""); err != nil {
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
