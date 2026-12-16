package ticketspublish

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/ticketsmove"
	"github.com/elentok/gx/tickets/schema"
	designslices "github.com/elentok/gx/tickets/slices"
	"github.com/elentok/gx/tickets/ticketspec"
)

var threeFiles = []string{"01-a.md", "02-b.md", "03-c.md"}

// killOnWrite kills publish into mine:e at the nth ticket write: a panic skips
// the rollback that a returned error would run.
func killOnWrite(t *testing.T, d Deps, manifest string, n int) {
	t.Helper()
	calls := 0
	d.WriteFile = func(path string, data []byte, mode os.FileMode) error {
		if calls++; calls == n {
			panic("killed")
		}
		return os.WriteFile(path, data, mode)
	}
	defer func() {
		if r := recover(); r != "killed" {
			t.Fatalf("publish was not killed: %v\n%s", r, publishOut(d))
		}
	}()
	_, _ = republish(t, d, manifest)
}

// shareFile makes the chained tickets a, b and c name one file of the repo, so
// that a repeat which judged a written ticket as new would refuse the overlap.
func shareFile(t *testing.T, d Deps, manifest string) {
	t.Helper()
	cwd, err := d.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	writeTicketFile(t, filepath.Join(cwd, "shared.go"), "package shared\n")
	for _, n := range []string{"a", "b", "c"} {
		writeTicketFile(t, filepath.Join(filepath.Dir(manifest), n+".md"), "# "+n+"\n\n## Test seams\n\nnone — covered elsewhere\n\n## Where to look\n\n- `shared.go`\n")
	}
}

func wantStatuses(t *testing.T, project string, want ...string) {
	t.Helper()
	files := issueFiles(t, project)
	if got := issueNames(t, project, "e"); !slices.Equal(got, threeFiles) {
		t.Fatalf("files = %v, want %v", got, threeFiles)
	}
	for i, name := range threeFiles {
		if !strings.Contains(files[name], "status: "+want[i]+"\n") {
			t.Errorf("%s is not %s:\n%s", name, want[i], files[name])
		}
	}
}

func setStatus(t *testing.T, project, name string, status schema.Status) {
	t.Helper()
	if err := schema.UpdateTicket(filepath.Join(project, "e", "issues", name), func(tk *schema.Ticket) { tk.Status = status }); err != nil {
		t.Fatal(err)
	}
}

func TestPublishResumeAfterKill(t *testing.T) {
	// Writes 1-3 are the drafts, 4-6 the opens.
	for name, kill := range map[string]int{"one draft written": 2, "no ticket open": 4} {
		t.Run(name, func(t *testing.T) {
			d, project, manifest := setupPublish(t)
			shareFile(t, d, manifest)
			killOnWrite(t, d, manifest, kill)

			if out, err := republish(t, d, manifest); err != nil {
				t.Fatalf("repeat: %v\n%s", err, out)
			}
			wantStatuses(t, project, "open", "open", "open")
		})
	}
}

func TestPublishResumeKeepsAPersonsDraft(t *testing.T) {
	d, project, manifest := setupPublish(t)
	killOnWrite(t, d, manifest, 5)
	setStatus(t, project, "01-a.md", schema.StatusDraft)

	if out, err := republish(t, d, manifest); err != nil {
		t.Fatalf("repeat: %v\n%s", err, out)
	}
	wantStatuses(t, project, "draft", "open", "open")
}

func TestPublishFailedRunKeepsTheKilledRunsTickets(t *testing.T) {
	d, project, manifest := setupPublish(t)
	killOnWrite(t, d, manifest, 2)
	d.WriteFile = func(path string, data []byte, mode os.FileMode) error {
		if strings.HasSuffix(path, "03-c.md") {
			return os.ErrPermission
		}
		return os.WriteFile(path, data, mode)
	}

	if _, err := republish(t, d, manifest); err == nil {
		t.Fatal("want a write error")
	}
	if got := issueNames(t, project, "e"); !slices.Equal(got, threeFiles[:1]) {
		t.Errorf("files = %v, want %v", got, threeFiles[:1])
	}
	record, err := ticketspec.ReadPublished(manifest)
	if err != nil || len(record.Tickets) != 1 || record.Tickets[0].Slug != "a" {
		t.Errorf("rows = %+v, %v; want a's alone", record.Tickets, err)
	}
}

func TestPublishRecord_RollbackAfterASecondSliceFails(t *testing.T) {
	d, project := splitPublish(t, twoSlices)
	manifest := filepath.Join(project, "e", "drafts", "manifest.yaml")
	before, err := ticketspec.ReadPublished(manifest)
	if err != nil {
		t.Fatal(err)
	}
	d.WriteFile = func(path string, data []byte, perm os.FileMode) error {
		if strings.Contains(path, "e-impl-2") {
			return errors.New("disk full")
		}
		return os.WriteFile(path, data, perm)
	}
	if err := execute(t, []string{"tickets", "publish", "mine:e-impl"}, d); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("err = %v, want the injected fault", err)
	}
	after, err := ticketspec.ReadPublished(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Tickets)+len(before.Epics) != 0 {
		t.Fatalf("record before the run = %+v, want it empty", before)
	}
	if len(after.Tickets)+len(after.Epics) != 0 {
		t.Errorf("record = %+v, want the one before the run, %+v", after, before)
	}
}

func TestPublishResumeFinishesTheEpic(t *testing.T) {
	for _, name := range []string{"no list entry", "no epic ticket file"} {
		t.Run(name, func(t *testing.T) {
			d, project, manifest := setupPublish(t)
			addMapDesign(t, d)
			publish := []string{"tickets", "publish", "mine:m-impl", "--manifest", manifest}
			into := func() Deps {
				if err := execute(t, publish, d); err != nil {
					t.Fatalf("publish: %v\n%s", err, publishOut(d))
				}
				return d
			}
			killIntoSlice(t, d, publish)
			unlist(t, project, manifest)
			epicFile := filepath.Join(project, "m-impl", "ticket.md")
			if name == "no epic ticket file" {
				if err := os.Remove(epicFile); err != nil {
					t.Fatal(err)
				}
			}

			into()
			if got := designSlices(project); len(got) != 1 || got[0].Epic != "m-impl" {
				t.Fatalf("Slices = %+v, want m-impl once", got)
			}
			if _, err := os.Stat(epicFile); err != nil {
				t.Errorf("epic ticket file: %v", err)
			}

			// A Person removes the entry of a complete epic.
			unlist(t, project, "")
			into()
			if got := designSlices(project); len(got) != 0 {
				t.Errorf("Slices = %+v, want the entry to stay removed", got)
			}
		})
	}
}

// killIntoSlice kills a publish at its first ticket write.
func killIntoSlice(t *testing.T, d Deps, args []string) {
	t.Helper()
	d.WriteFile = func(string, []byte, os.FileMode) error { panic("killed") }
	defer func() {
		if r := recover(); r != "killed" {
			t.Fatalf("publish was not killed: %v\n%s", r, publishOut(d))
		}
	}()
	_ = execute(t, args, d)
}

// unlist removes the Design's list entry, and with a manifest also the epic's
// done mark, as a run killed inside the epic creation leaves them.
func unlist(t *testing.T, project, manifest string) {
	t.Helper()
	if err := designslices.Remove(filepath.Join(project, "m"), "m-impl"); err != nil {
		t.Fatal(err)
	}
	if manifest == "" {
		return
	}
	// Edited as text, so this file also builds against the code before the notes.
	path := ticketspec.PublishedPath(manifest)
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), `"done": true`) {
		t.Fatalf("no done epic note: %v\n%s", err, raw)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), `"done": true`, `"done": false`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// closedBy records the note of each follow-up publish closes, then closes it.
func closedBy(d *Deps) *[]string {
	var closed []string
	env := d.Env
	d.CloseFollowUp = func(addr, reason, note string, w io.Writer) error {
		closed = append(closed, addr+": "+note)
		return ticketsmove.CloseFollowUp(env, addr, reason, note, w)
	}
	return &closed
}

func TestPublishResumeClosesPromotedFollowUps(t *testing.T) {
	for _, name := range []string{"killed", "close failed"} {
		t.Run(name, func(t *testing.T) {
			d, project, manifest := promoteFixture(t, "follow-ups/01", "follow-ups/01")
			if name == "killed" {
				killOnWrite(t, d, manifest, 2)
			} else {
				d.CloseFollowUp = func(string, string, string, io.Writer) error { return errors.New("boom") }
				if _, err := republish(t, d, manifest); err == nil {
					t.Fatal("want a close error")
				}
			}
			closed := closedBy(&d)

			for range 2 {
				if out, err := republish(t, d, manifest); err != nil {
					t.Fatalf("repeat: %v\n%s", err, out)
				}
			}
			want := []string{"mine:follow-ups/01: promoted to mine:e/01, mine:e/02"}
			if !slices.Equal(*closed, want) {
				t.Errorf("closed = %q, want %q", *closed, want)
			}
			if raw := archivedByTitle(t, project, "01"); !strings.Contains(raw, "reason: promoted") {
				t.Errorf("follow-up:\n%s", raw)
			}
		})
	}
}

func TestPublishResumeAcceptsOnlyItsOwnPromotedFollowUp(t *testing.T) {
	d, project, manifest := groupFixture(t, groupEntry{slug: "a", from: "follow-ups/01"})
	mustPublish(t, d, manifest)
	if err := ticketsmove.CloseFollowUp(d.Env, "mine:follow-ups/02", "obsolete", "gone", io.Discard); err != nil {
		t.Fatal(err)
	}
	cite := func(slug, from string) {
		writeTicketFile(t, filepath.Join(filepath.Dir(manifest), slug+".md"), "# "+slug+"\n"+shapeSections+groupCriteria(from))
		raw, err := os.ReadFile(manifest)
		if err != nil {
			t.Fatal(err)
		}
		writeManifest(t, filepath.Dir(manifest), string(raw)+"- slug: "+slug+"\n  type: implement\n  body: "+slug+".md\n  from: "+from+"\n")
	}
	closed := closedBy(&d)

	cite("b", "follow-ups/01")
	if out, err := republish(t, d, manifest); err != nil {
		t.Fatalf("already promoted: %v\n%s", err, out)
	}
	if len(*closed) != 0 {
		t.Errorf("closed again: %q", *closed)
	}

	cite("c", "follow-ups/02")
	if _, err := republish(t, d, manifest); err == nil || !strings.Contains(err.Error(), "follow-ups/02") {
		t.Errorf("want a refusal of follow-ups/02, got %v", err)
	}
	if got := issueNames(t, project, "e"); !slices.Equal(got, threeFiles[:2]) {
		t.Errorf("files = %v", got)
	}
}
