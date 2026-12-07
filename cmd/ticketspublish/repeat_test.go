package ticketspublish

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
	ticketscmd "github.com/elentok/gx/cmd/tickets"
	"github.com/elentok/gx/cmd/ticketsmove"
)

// republish publishes into mine:e again and returns that run's output alone.
func republish(t *testing.T, d Deps, manifest string, extra ...string) (string, error) {
	t.Helper()
	d.Stdout.(*bytes.Buffer).Reset()
	err := execute(t, append([]string{"tickets", "publish", "mine:e", "--manifest", manifest}, extra...), d)
	return publishOut(d), err
}

func issueFiles(t *testing.T, project string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, name := range issueNames(t, project, "e") {
		raw, err := os.ReadFile(filepath.Join(project, "e", "issues", name))
		if err != nil {
			t.Fatal(err)
		}
		out[name] = string(raw)
	}
	return out
}

// addEntry appends an implement ticket with the body to the manifest.
func addEntry(t *testing.T, manifest, slug, blockedBy, body string) {
	t.Helper()
	writeTicketFile(t, filepath.Join(filepath.Dir(manifest), slug+".md"), "# "+slug+"\n\n"+body+"\n"+shapeSections)
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	writeManifest(t, filepath.Dir(manifest), string(raw)+"- slug: "+slug+"\n  type: implement\n  blocked_by: ["+blockedBy+"]\n  body: "+slug+".md\n")
}

func TestPublishRepeatWritesNothing(t *testing.T) {
	d, project, manifest := setupPublish(t)
	cwd, err := d.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	writeTicketFile(t, filepath.Join(cwd, "shared.go"), "package shared\n")
	for _, n := range []string{"a", "b"} {
		writeTicketFile(t, filepath.Join(filepath.Dir(manifest), n+".md"), "# "+n+"\n\n## Test seams\n\nnone — covered elsewhere\n\n## Where to look\n\n- `shared.go`\n")
	}
	first, err := republish(t, d, manifest)
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	files := issueFiles(t, project)

	for _, extra := range [][]string{nil, {"--dry-run"}} {
		out, err := republish(t, d, manifest, extra...)
		// The first run's lint report is above its table; a repeat lints nothing.
		if err != nil || !strings.HasPrefix(out, "SLUG") || !strings.HasSuffix(first, out) {
			t.Errorf("repeat %v: err %v, output:\n%s\nwant:\n%s", extra, err, out, first)
		}
	}
	got := issueFiles(t, project)
	if len(got) != len(files) {
		t.Fatalf("files = %v", issueNames(t, project, "e"))
	}
	for name, raw := range files {
		if got[name] != raw {
			t.Errorf("%s changed:\n%s", name, got[name])
		}
	}
}

func TestPublishRepeatSkipsDeletedTicket(t *testing.T) {
	d, project, manifest := setupPublish(t)
	mustPublish(t, d, manifest)
	if err := os.Remove(filepath.Join(project, "e", "issues", "03-c.md")); err != nil {
		t.Fatal(err)
	}
	// A written ticket's body file is no longer read.
	if err := os.Remove(filepath.Join(filepath.Dir(manifest), "a.md")); err != nil {
		t.Fatal(err)
	}

	out, err := republish(t, d, manifest)
	if err != nil || !strings.Contains(out, "deleted, skipped") {
		t.Fatalf("repeat: err %v\n%s", err, out)
	}
	out, err = republish(t, d, manifest, "--json")
	if err != nil || !strings.Contains(out, `{"slug":"c","address":"mine:e/03","window":0,"deleted":true}`) {
		t.Fatalf("json: err %v\n%s", err, out)
	}

	addEntry(t, manifest, "new", "b", "see {{b}}")
	if _, err := republish(t, d, manifest); err != nil {
		t.Fatalf("added entry: %v", err)
	}
	// The deleted ticket's ID goes to the new one.
	want := []string{"01-a.md", "02-b.md", "03-new.md"}
	if got := issueNames(t, project, "e"); !slices.Equal(got, want) {
		t.Fatalf("files = %v, want %v", got, want)
	}
	raw := issueFiles(t, project)["03-new.md"]
	if !strings.Contains(raw, "see 02") || !strings.Contains(raw, `- "02"`) {
		t.Errorf("new ticket does not hold b's ID:\n%s", raw)
	}

	for slug, entry := range map[string]struct{ blockedBy, body string }{
		"blocked": {"c", ""},
		"cites":   {"b", "see {{c}}"},
	} {
		before, err := os.ReadFile(manifest)
		if err != nil {
			t.Fatal(err)
		}
		addEntry(t, manifest, slug, entry.blockedBy, entry.body)
		_, err = republish(t, d, manifest, "--allow-unordered-refs")
		if err == nil || !strings.Contains(err.Error(), slug+": ") || !strings.Contains(err.Error(), "c, whose ticket mine:e/03 was deleted") {
			t.Errorf("%s: want a refusal naming both, got %v", slug, err)
		}
		writeManifest(t, filepath.Dir(manifest), string(before))
	}
	if got := issueNames(t, project, "e"); !slices.Equal(got, want) {
		t.Errorf("a refusal wrote: %v", got)
	}
}

func TestPublishRepeatFollowsMovedTicket(t *testing.T) {
	d, project, manifest := setupPublish(t)
	// c has no edge, so that it can move to another epic.
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	writeManifest(t, filepath.Dir(manifest), strings.Replace(string(raw), "  blocked_by: [b]\n", "", 1))
	writeTicketFile(t, filepath.Join(filepath.Dir(manifest), "c.md"), "# c\n"+shapeSections)
	mustPublish(t, d, manifest)
	if err := os.MkdirAll(filepath.Join(project, "f"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTicketFile(t, filepath.Join(project, "f", "ticket.md"), "---\nkind: loop\nstatus: open\n---\n\n# f\n")
	move := ticketscmd.New(ticketscmd.Deps{Env: d.Env}, ticketsmove.NewMoveCmd(d.Env))
	if err := cmdtest.Run(t, d.Env, []string{"tickets", "move", "mine:e/03", "f"}, move); err != nil {
		t.Fatalf("move: %v", err)
	}

	out, err := republish(t, d, manifest)
	if err != nil || !strings.Contains(out, "mine:f/01") {
		t.Fatalf("repeat: err %v\n%s", err, out)
	}
	if got := issueNames(t, project, "e"); len(got) != 2 {
		t.Errorf("files = %v", got)
	}

	addEntry(t, manifest, "cites", "b", "see {{c}}")
	if _, err := republish(t, d, manifest, "--allow-unordered-refs"); err != nil {
		t.Fatalf("reference to a moved ticket: %v", err)
	}
	if raw := issueFiles(t, project)["03-cites.md"]; !strings.Contains(raw, "see mine:f/01") {
		t.Errorf("want the full address:\n%s", raw)
	}
	addEntry(t, manifest, "blocked", "c", "")
	_, err = republish(t, d, manifest, "--allow-unordered-refs")
	if err == nil || !strings.Contains(err.Error(), "blocked: ") || !strings.Contains(err.Error(), "c, whose ticket is now mine:f/01") {
		t.Errorf("want a cross-epic refusal, got %v", err)
	}
}

func TestPublishRepeatAcceptsClosedFollowUp(t *testing.T) {
	d, project, manifest := promoteFixture(t, "follow-ups/01", "follow-ups/02")
	mustPublish(t, d, manifest)

	out, err := republish(t, d, manifest)
	if err != nil || !strings.Contains(out, "mine:e/02") {
		t.Fatalf("repeat: err %v\n%s", err, out)
	}
	if got := issueNames(t, project, "e"); len(got) != 2 {
		t.Errorf("files = %v", got)
	}
}

func TestPublishRepeatAfterRollbackWritesSameIDs(t *testing.T) {
	d, project, manifest := setupPublish(t)
	existingEpic(t, project)
	// Fails at the first opening, when every row already says draft.
	d.WriteFile = func(path string, data []byte, mode os.FileMode) error {
		if strings.Contains(string(data), "status: open") {
			return os.ErrPermission
		}
		return os.WriteFile(path, data, mode)
	}
	if _, err := republish(t, d, manifest); err == nil {
		t.Fatal("want a write error")
	}
	d.WriteFile = nil

	if _, err := republish(t, d, manifest); err != nil {
		t.Fatalf("retry: %v", err)
	}
	want := []string{"01-old.md", "02-a.md", "03-b.md", "04-c.md"}
	if got := issueNames(t, project, "e"); !slices.Equal(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
}
