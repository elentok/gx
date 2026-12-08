package ticketmigrate

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/slices"
)

func TestBackfillSliceNeeds_FillsEachSplitOnceAndRerunWritesNothing(t *testing.T) {
	root := t.TempDir()
	write := func(path, content string) {
		t.Helper()
		p := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	design := func(dir, list string) {
		t.Helper()
		write(dir+"/ticket.md", "---\nkind: map\nstatus: open\nslices: "+list+"\n---\n\n# "+dir+"\n")
	}
	design("three", "[{epic: a, branch: a}, {epic: b, branch: b}, {epic: c, branch: c}]")
	design(".archive/old", "[{epic: o1, branch: o1}, {epic: o2, branch: o2}]")
	design("one", "[{epic: one-impl, branch: one-impl}]")
	design("confirmed", "[{epic: d1, branch: d1}, {epic: d2, branch: d2}]")
	write("confirmed/drafts/manifest.yaml", "slices:\n  - {epic: d1, needs: []}\n  - {epic: d2, needs: []}\n")
	design("partly", "[{epic: p1, branch: p1}, {epic: p2, branch: p2}, {epic: p3, branch: p3, needs: [p1]}]")
	design("keyless", "[{epic: k1, branch: k1}, {epic: k2, branch: k2}]")
	write("keyless/drafts/manifest.yaml", "slices:\n  - {epic: k1}\n  - {epic: k2}\n")

	changes, err := BackfillSliceNeeds(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 3 {
		t.Fatalf("first run made %d changes, want 3: %v", len(changes), changes)
	}
	for dir, want := range map[string][][]string{
		"three":        {nil, {"a"}, {"a", "b"}},
		".archive/old": {nil, {"o1"}},
		"keyless":      {nil, {"k1"}},
		"one":          {nil},
		"confirmed":    {nil, nil},
		"partly":       {nil, nil, {"p1"}},
	} {
		var got [][]string
		for _, e := range tickets.LoadEpicTicketMD(filepath.Join(root, dir)).Slices {
			got = append(got, e.Needs)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: needs = %q, want %q", dir, got, want)
		}
	}
	got := tickets.LoadEpicTicketMD(filepath.Join(root, "three")).Slices[2]
	if want := (slices.Entry{Epic: "c", Branch: "c", Needs: []string{"a", "b"}}); !reflect.DeepEqual(got, want) {
		t.Errorf("third entry = %+v, want %+v", got, want)
	}

	again, err := BackfillSliceNeeds(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Errorf("rerun made changes: %v", again)
	}
}
