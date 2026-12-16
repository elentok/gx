package ticketspublish

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	designslices "github.com/elentok/gx/tickets/slices"
)

const threeSlices = `slices:
  - {epic: e-impl-1, title: First, delivers: one, stories: ["1"]}
  - {epic: e-impl-2, title: Second, delivers: two, needs: [e-impl-1]}
  - {epic: e-impl-3, title: Third, delivers: three, needs: [e-impl-1]}
tickets:
  - {slug: a, type: implement, body: a.md, slice: 1}
  - {slug: b, type: implement, body: b.md, slice: 2}
  - {slug: c, type: implement, body: c.md, slice: 3}
`

// reorderedThree publishes threeSlices and then swaps the last two Slices as
// the reorder leaves them: the list order and each Slice's blocker.
func reorderedThree(t *testing.T) (d Deps, project, drafts string) {
	t.Helper()
	d, project = splitPublish(t, threeSlices)
	drafts = filepath.Join(project, "e", "drafts")
	if err := execute(t, splitAgain, d); err != nil {
		t.Fatalf("publish: %v\n%s", err, publishOut(d))
	}
	design := filepath.Join(project, "e")
	list := tickets.LoadEpicTicketMD(design).Slices
	third := list[2]
	if err := designslices.Remove(design, third.Epic); err != nil {
		t.Fatal(err)
	}
	if err := designslices.Append(design, 1, third); err != nil {
		t.Fatal(err)
	}
	for epic, blocker := range map[string]string{"e-impl-3": "e-impl-1", "e-impl-2": "e-impl-3"} {
		refs := []string{blocker}
		if err := epicwrite.UpdateEpicFields(filepath.Join(project, epic, "ticket.md"), epicwrite.EpicUpdate{BlockedBy: &refs}); err != nil {
			t.Fatal(err)
		}
	}
	return d, project, drafts
}

// storeFiles is every file of the store by path, with its contents.
func storeFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		raw, err := os.ReadFile(path)
		files[path] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func slicesAndBlockers(project string) []string {
	var out []string
	for _, e := range tickets.LoadEpicTicketMD(filepath.Join(project, "e")).Slices {
		out = append(out, e.Epic+" <- "+strings.Join(tickets.LoadEpicTicketMD(filepath.Join(project, e.Epic)).BlockedBy, ","))
	}
	return out
}

func TestPublishAgainAfterAReorderChangesNothing(t *testing.T) {
	d, project, _ := reorderedThree(t)
	before, order := storeFiles(t, filepath.Dir(project)), slicesAndBlockers(project)

	if err := execute(t, splitAgain, d); err != nil {
		t.Fatalf("publish again: %v\n%s", err, publishOut(d))
	}
	after := storeFiles(t, filepath.Dir(project))
	for path, text := range before {
		if got, ok := after[path]; !ok || got != text {
			t.Errorf("%s changed:\n%s", path, got)
		}
	}
	for path := range after {
		if _, ok := before[path]; !ok {
			t.Errorf("%s was added", path)
		}
	}
	if got := slicesAndBlockers(project); !slices.Equal(got, order) {
		t.Errorf("order = %v, want %v", got, order)
	}
}

func TestPublishAgainAfterAReorderWritesOnlyTheNewTicket(t *testing.T) {
	d, project, drafts := reorderedThree(t)
	order := slicesAndBlockers(project)
	writeTicketFile(t, filepath.Join(drafts, "d.md"), "# d\n\nBuild it.\n"+shapeSections)
	writeManifest(t, drafts, threeSlices+"  - {slug: d, type: implement, body: d.md, slice: 2}\n")

	if err := execute(t, splitAgain, d); err != nil {
		t.Fatalf("publish again: %v\n%s", err, publishOut(d))
	}
	if got := strings.Join(issueNames(t, project, "e-impl-2"), " "); got != "01-b.md 02-d.md" {
		t.Errorf("e-impl-2 holds %q", got)
	}
	if got := slicesAndBlockers(project); !slices.Equal(got, order) {
		t.Errorf("order = %v, want %v", got, order)
	}
}

func TestPublishAgainAfterAReorderRefusesABlockerOnALaterSlice(t *testing.T) {
	d, project, drafts := reorderedThree(t)
	// Manifest Slice 3 now comes before manifest Slice 2, so b is a later Slice.
	writeTicketFile(t, filepath.Join(drafts, "d.md"), "# d\n\nBuild it.\n"+shapeSections)
	writeManifest(t, drafts, threeSlices+"  - {slug: d, type: implement, body: d.md, slice: 3, blocked_by: [b]}\n")
	before := storeFiles(t, filepath.Dir(project))

	err := execute(t, splitAgain, d)
	if err == nil || !strings.Contains(err.Error(), "d: blocked_by names b, a ticket of a later Slice") {
		t.Fatalf("err = %v, want d and b named\n%s", err, publishOut(d))
	}
	if after := storeFiles(t, filepath.Dir(project)); !equalFiles(before, after) {
		t.Error("a refused publish wrote files")
	}
}

func equalFiles(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}
