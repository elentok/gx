package ticketspublish

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/ticketspec"
)

// splitBodies is splitPublish with the given bodies under the shape sections.
func splitBodies(t *testing.T, manifest string, bodies map[string]string) (d Deps, project string) {
	t.Helper()
	d, project = splitPublish(t, manifest)
	for slug, body := range bodies {
		writeTicketFile(t, filepath.Join(project, "e", "drafts", slug+".md"), "# "+slug+"\n\n"+body+"\n"+shapeSections)
	}
	return d, project
}

const refSlices = `slices:
  - {epic: e-impl-1, title: First, delivers: one, stories: ["1"]}
  - {epic: e-impl-2, title: Second, delivers: two, refactor: true}
tickets:
  - {slug: a, type: implement, body: a.md, slice: 1}
  - {slug: b, type: implement, body: b.md, slice: 2, blocked_by: [a]}
  - {slug: c, type: implement, body: c.md, slice: 2, blocked_by: [b]}
`

func readIssue(t *testing.T, project, epic, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(project, epic, "issues", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestPublishSplitReferences(t *testing.T) {
	d, project := splitBodies(t, refSlices, map[string]string{
		"b": "After {{a}}.",
		"c": "After {{b}}, and {{a}} with no blocker on it.",
	})
	if err := execute(t, []string{"tickets", "publish", "mine:e-impl", "--dry-run", "--json"}, d); err != nil {
		t.Fatalf("dry run: %v\n%s", err, publishOut(d))
	}
	var rows []publishedTicket
	if err := json.NewDecoder(strings.NewReader(publishOut(d))).Decode(&rows); err != nil {
		t.Fatalf("%v\n%s", err, publishOut(d))
	}
	var got []string
	for _, r := range rows {
		got = append(got, r.Address)
	}
	if want := "mine:e-impl-1/01 mine:e-impl-2/01 mine:e-impl-2/02"; strings.Join(got, " ") != want {
		t.Errorf("addresses = %v, want %s", got, want)
	}
	noDir(t, project, "e-impl-1")
	noDir(t, project, "e-impl-2")

	if err := execute(t, []string{"tickets", "publish", "mine:e-impl"}, d); err != nil {
		t.Fatalf("publish: %v\n%s", err, publishOut(d))
	}
	b := readIssue(t, project, "e-impl-2", "01-b.md")
	if !strings.Contains(b, "After mine:e-impl-1/01.") || strings.Contains(b, "blocked_by") {
		t.Errorf("b wants the full address and no blocker:\n%s", b)
	}
	c := readIssue(t, project, "e-impl-2", "02-c.md")
	if !strings.Contains(c, "After 01, and mine:e-impl-1/01 with") || !strings.Contains(c, "blocked_by:\n    - \"01\"\n") {
		t.Errorf("c wants its Slice's number and blocker kept:\n%s", c)
	}
}

// A run killed between the two Slices leaves the first written.
func TestPublishSplitReferencesOnRepeat(t *testing.T) {
	d, project := splitBodies(t, refSlices, map[string]string{"b": "After {{a}}."})
	if err := execute(t, []string{"tickets", "publish", "mine:e-impl"}, d); err != nil {
		t.Fatalf("publish: %v\n%s", err, publishOut(d))
	}
	for _, name := range []string{"01-b.md", "02-c.md"} {
		if err := os.Remove(filepath.Join(project, "e-impl-2", "issues", name)); err != nil {
			t.Fatal(err)
		}
	}
	_, manifest := ticketspec.DesignDrafts(project, "e-impl")
	record, err := ticketspec.ReadPublished(manifest)
	if err != nil {
		t.Fatal(err)
	}
	record.Remove("mine:e-impl-2", "b")
	record.Remove("mine:e-impl-2", "c")
	if err := ticketspec.WritePublished(manifest, record); err != nil {
		t.Fatal(err)
	}
	if err := execute(t, []string{"tickets", "publish", "mine:e-impl"}, d); err != nil {
		t.Fatalf("repeat: %v\n%s", err, publishOut(d))
	}
	if b := readIssue(t, project, "e-impl-2", "01-b.md"); !strings.Contains(b, "After mine:e-impl-1/01.") {
		t.Errorf("repeat run:\n%s", b)
	}
}

func TestPublishSplitRefusesALaterSlice(t *testing.T) {
	for name, tc := range map[string]struct{ manifest, body, want string }{
		"reference": {refSlices, "Before {{b}}.", "body refers to {{b}}"},
		"blocker": {strings.Replace(refSlices, "slice: 1}", "slice: 1, blocked_by: [b]}", 1), "Build it.",
			"a: blocked_by names b, a ticket of a later Slice"},
	} {
		t.Run(name, func(t *testing.T) {
			manifest := tc.manifest
			if name == "blocker" {
				manifest = strings.Replace(manifest, "slice: 2, blocked_by: [a]}", "slice: 2}", 1)
			}
			d, project := splitBodies(t, manifest, map[string]string{"a": tc.body})
			err := execute(t, []string{"tickets", "publish", "mine:e-impl"}, d)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			noDir(t, project, "e-impl-1")
		})
	}
}

// An earlier Slice that fails to plan does not turn its tickets into later ones.
func TestPublishSplitBlamesOnlyLaterSlices(t *testing.T) {
	d, project := splitPublish(t, refSlices)
	_, manifest := ticketspec.DesignDrafts(project, "e-impl")
	progress := ticketspec.Progress{Tickets: []ticketspec.TicketProgress{{Slug: "a", State: ticketspec.ProgressRefused}}}
	if err := ticketspec.WriteProgress(manifest, progress); err != nil {
		t.Fatal(err)
	}
	err := execute(t, []string{"tickets", "publish", "mine:e-impl"}, d)
	if err == nil || !strings.Contains(err.Error(), "a: refused") {
		t.Fatalf("err = %v, want the missing hand-in", err)
	}
	if strings.Contains(err.Error(), "later Slice") {
		t.Errorf("err = %v, want no later-Slice line", err)
	}
}

// A name an earlier Slice creates is planned for a later one.
func TestPublishSplitPlansNames(t *testing.T) {
	d, _ := splitBodies(t, strings.Replace(refSlices, ", blocked_by: [a]", "", 1), map[string]string{
		"a": "## What to build\n\nAdd `docs/nowhere.md`.",
		"b": "Read `docs/nowhere.md`.",
	})
	if err := execute(t, []string{"tickets", "publish", "mine:e-impl"}, d); err != nil {
		t.Fatalf("publish: %v\n%s", err, publishOut(d))
	}
}

func TestPublishSplitFileOverlap(t *testing.T) {
	const where = "## Where to look\n\n`docs/shared.md`"
	// The claim lint would refuse the file no checkout has.
	args := []string{"tickets", "publish", "mine:e-impl", "--allow-claim-misses"}

	// One home per test, so each case is its own subtest.
	t.Run("two Slices", func(t *testing.T) {
		d, _ := splitBodies(t, refSlices, map[string]string{"a": where, "b": where})
		if err := execute(t, args, d); err != nil {
			t.Fatalf("publish: %v\n%s", err, publishOut(d))
		}
	})
	t.Run("one Slice", func(t *testing.T) {
		unchained := strings.Replace(refSlices, ", blocked_by: [b]", "", 1)
		d, project := splitBodies(t, unchained, map[string]string{"b": where, "c": where})
		if err := execute(t, args, d); err == nil || !strings.Contains(err.Error(), "b and c both name docs/shared.md") {
			t.Fatalf("err = %v, want b and c refused", err)
		}
		noDir(t, project, "e-impl-1")
	})
}
