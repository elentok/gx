package ticketspublish

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/slices"
)

const twoSlices = `slices:
  - {epic: e-impl-1, title: First, delivers: one, stories: ["1", "2"]}
  - {epic: e-impl-2, title: Second, delivers: two, refactor: true}
tickets:
  - {slug: a, type: implement, body: a.md, slice: 1}
  - {slug: b, type: implement, body: b.md, slice: 2}
  - {slug: c, type: implement, body: c.md, slice: 2, blocked_by: [b]}
`

// splitPublish is designPublish with manifest in the drafts folder of map "e".
func splitPublish(t *testing.T, manifest string) (d Deps, project string) {
	t.Helper()
	d, project, drafts := designPublish(t)
	writeManifest(t, drafts, manifest)
	for _, n := range []string{"a", "b", "c"} {
		writeTicketFile(t, filepath.Join(drafts, n+".md"), "# "+n+"\n\nBuild it.\n"+shapeSections)
	}
	return d, project
}

func TestPublishSplit(t *testing.T) {
	d, project := splitPublish(t, twoSlices)
	want := []slices.Entry{
		{Epic: "e-impl-1", Branch: "e-impl-1", Title: "First", Delivers: "one", Stories: []string{"1", "2"}},
		{Epic: "e-impl-2", Branch: "e-impl-2", Title: "Second", Delivers: "two", Refactor: true, Needs: []string{"e-impl-1"}},
	}
	// The repeat run finds everything written and lists nothing twice.
	for range 2 {
		if err := execute(t, []string{"tickets", "publish", "mine:e-impl"}, d); err != nil {
			t.Fatalf("publish: %v\n%s", err, publishOut(d))
		}
		design := tickets.LoadEpicTicketMD(filepath.Join(project, "e"))
		if !reflect.DeepEqual(design.Slices, want) {
			t.Fatalf("slices = %+v, want %+v", design.Slices, want)
		}
		if design.CompletedAt.IsZero() {
			t.Error("the Design has no completed_at")
		}
	}

	for epic, files := range map[string]string{"e-impl-1": "01-a.md", "e-impl-2": "01-b.md 02-c.md"} {
		if got := strings.Join(issueNames(t, project, epic), " "); got != files {
			t.Errorf("%s holds %q, want %q", epic, got, files)
		}
		md := tickets.LoadEpicTicketMD(filepath.Join(project, epic))
		if md.Status != "draft" || md.Base != "" {
			t.Errorf("%s: status %q base %q, want draft and no base", epic, md.Status, md.Base)
		}
	}
	second := tickets.LoadEpicTicketMD(filepath.Join(project, "e-impl-2"))
	if got := strings.Join(second.BlockedBy, " "); got != "e-impl-1" {
		t.Errorf("e-impl-2 blocked_by = %q", got)
	}
	noDir(t, project, "e-impl")
}

func TestPublish_ThreeSlicesWriteOneTicketEach(t *testing.T) {
	d, project := splitPublish(t, `slices:
  - {epic: e-impl-1, title: First, delivers: one}
  - {epic: e-impl-2, title: Second, delivers: two}
  - {epic: e-impl-3, title: Third, delivers: three}
tickets:
  - {slug: a, type: implement, body: a.md, slice: 1}
  - {slug: b, type: implement, body: b.md, slice: 2}
  - {slug: c, type: implement, body: c.md, slice: 3}
`)
	if err := execute(t, []string{"tickets", "publish", "mine:e-impl"}, d); err != nil {
		t.Fatalf("publish: %v\n%s", err, publishOut(d))
	}
	for epic, files := range map[string]string{"e-impl-1": "01-a.md", "e-impl-2": "01-b.md", "e-impl-3": "01-c.md"} {
		if got := strings.Join(issueNames(t, project, epic), " "); got != files {
			t.Errorf("%s holds %q, want %q", epic, got, files)
		}
	}
}

func TestPublishSplitWritesTheManifestNeeds(t *testing.T) {
	d, project := splitPublish(t, `slices:
  - {epic: e-impl-1, title: First, delivers: one, stories: ["1"], needs: []}
  - {epic: e-impl-2, title: Second, delivers: two, refactor: true, needs: []}
  - {epic: e-impl-3, title: Third, delivers: three, refactor: true, needs: [e-impl-1]}
tickets:
  - {slug: a, type: implement, body: a.md, slice: 1}
  - {slug: b, type: implement, body: b.md, slice: 2}
  - {slug: c, type: implement, body: c.md, slice: 3}
`)
	if err := execute(t, []string{"tickets", "publish", "mine:e-impl"}, d); err != nil {
		t.Fatalf("publish: %v\n%s", err, publishOut(d))
	}
	var got [][]string
	for _, e := range tickets.LoadEpicTicketMD(filepath.Join(project, "e")).Slices {
		got = append(got, e.Needs)
	}
	if want := [][]string{nil, nil, {"e-impl-1"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("needs = %q, want %q", got, want)
	}
}

func TestPublishOneNumberedSlice(t *testing.T) {
	d, project := splitPublish(t, "slices: [{epic: e-impl-1}]\ntickets:\n  - {slug: a, type: implement, body: a.md}\n")
	if err := execute(t, []string{"tickets", "publish", "mine:e-impl"}, d); err != nil {
		t.Fatalf("publish: %v\n%s", err, publishOut(d))
	}
	design := tickets.LoadEpicTicketMD(filepath.Join(project, "e"))
	if want := []slices.Entry{{Epic: "e-impl-1", Branch: "e-impl-1"}}; !reflect.DeepEqual(design.Slices, want) {
		t.Errorf("slices = %+v, want %+v", design.Slices, want)
	}
	if design.CompletedAt.IsZero() {
		t.Error("the Design has no completed_at")
	}
	noDir(t, project, "e-impl")
}

func TestPublishRefusesATakenSliceName(t *testing.T) {
	for name, tc := range map[string]struct{ manifest, branch string }{
		"second Slice":          {twoSlices, "e-impl-2"},
		"one Slice with branch": {"slices: [{epic: e-impl}]\ntickets:\n  - {slug: a, type: implement, body: a.md}\n", "e-impl"},
	} {
		t.Run(name, func(t *testing.T) {
			d, project := splitPublish(t, tc.manifest)
			cwd, _ := d.Getwd()
			if out, err := exec.Command("git", "-C", cwd, "branch", tc.branch).CombinedOutput(); err != nil {
				t.Fatalf("git branch: %v\n%s", err, out)
			}
			err := execute(t, []string{"tickets", "publish", "mine:e-impl"}, d)
			if err == nil || !strings.Contains(err.Error(), `branch "`+tc.branch+`" exists`) || strings.Contains(err.Error(), "pick another") {
				t.Fatalf("err = %v, want the branch named and no suggestion", err)
			}
			for _, epic := range []string{"e-impl", "e-impl-1", "e-impl-2"} {
				noDir(t, project, epic)
			}
		})
	}
}

func TestPublishSplitRollback(t *testing.T) {
	d, project := splitPublish(t, twoSlices)
	d.WriteFile = func(path string, data []byte, perm os.FileMode) error {
		if strings.Contains(path, "e-impl-2") {
			return errors.New("disk full")
		}
		return os.WriteFile(path, data, perm)
	}
	if err := execute(t, []string{"tickets", "publish", "mine:e-impl"}, d); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("err = %v, want the injected fault", err)
	}
	noDir(t, project, "e-impl-1")
	noDir(t, project, "e-impl-2")
	if got := tickets.LoadEpicTicketMD(filepath.Join(project, "e")).Slices; len(got) != 0 {
		t.Errorf("entries left behind: %+v", got)
	}

	// The record holds nothing of the failed run, so a retry writes everything.
	d.WriteFile = nil
	if err := execute(t, []string{"tickets", "publish", "mine:e-impl"}, d); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if got := issueNames(t, project, "e-impl-2"); len(got) != 2 {
		t.Errorf("retry wrote %v", got)
	}
}

// `gx tickets epic add` between draft and publish lists the first Slice with its
// epic and branch only.
func TestPublishSplitFillsAHandListedSlice(t *testing.T) {
	d, project := splitPublish(t, twoSlices)
	fields := epicwrite.EpicFields{Kind: tickets.KindLoop}
	if _, _, err := epicwrite.CreateListedEpic(t.TempDir(), project, "e-impl-1", fields, ""); err != nil {
		t.Fatal(err)
	}
	listed := []slices.Entry{{Epic: "e-impl-1", Branch: "e-impl-1"}}
	design := func() []slices.Entry { return tickets.LoadEpicTicketMD(filepath.Join(project, "e")).Slices }

	d.WriteFile = func(path string, data []byte, perm os.FileMode) error {
		if strings.Contains(path, "e-impl-2") {
			return errors.New("disk full")
		}
		return os.WriteFile(path, data, perm)
	}
	if err := execute(t, []string{"tickets", "publish", "mine:e-impl"}, d); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("err = %v, want the injected fault", err)
	}
	if got := design(); !reflect.DeepEqual(got, listed) {
		t.Fatalf("after the failed run slices = %+v, want %+v", got, listed)
	}

	d.WriteFile = nil
	if err := execute(t, []string{"tickets", "publish", "mine:e-impl"}, d); err != nil {
		t.Fatalf("publish: %v\n%s", err, publishOut(d))
	}
	want := slices.Entry{Epic: "e-impl-1", Branch: "e-impl-1", Title: "First", Delivers: "one", Stories: []string{"1", "2"}}
	if got := design(); len(got) != 2 || !reflect.DeepEqual(got[0], want) {
		t.Errorf("slices = %+v, want first %+v", got, want)
	}

	// A Slice epic that exists with no blocker gets it back.
	second := filepath.Join(project, "e-impl-2", "ticket.md")
	if err := epicwrite.UpdateEpicFields(second, epicwrite.EpicUpdate{BlockedBy: &[]string{}}); err != nil {
		t.Fatal(err)
	}
	if err := execute(t, []string{"tickets", "publish", "mine:e-impl"}, d); err != nil {
		t.Fatalf("repeat: %v\n%s", err, publishOut(d))
	}
	if got := tickets.LoadEpicTicketMD(filepath.Dir(second)).BlockedBy; strings.Join(got, " ") != "e-impl-1" {
		t.Errorf("e-impl-2 blocked_by = %v", got)
	}
	if raw, _ := os.ReadFile(second); strings.Contains(string(raw), "removable_blockers") {
		t.Errorf("chain blocker was tagged:\n%s", raw)
	}
}

func noDir(t *testing.T, project, epic string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(project, epic)); !os.IsNotExist(err) {
		t.Errorf("epic %s exists: %v", epic, err)
	}
}
