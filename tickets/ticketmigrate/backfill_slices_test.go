package ticketmigrate

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/slices"
)

func TestBackfillSlices_FillsEachDesignOnceAndRerunWritesNothing(t *testing.T) {
	root := t.TempDir()
	write := func(dir, fm string) {
		t.Helper()
		p := filepath.Join(root, dir)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "ticket.md"), []byte("---\n"+fm+"\n---\n\n# "+dir+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("live", "kind: map\nstatus: open")
	write("live-impl", "kind: loop\nstatus: open")
	write(".archive/old", "kind: map\nstatus: done")
	write(".archive/old-impl", "kind: loop\nstatus: done")
	write(".archive/agent-2-2", "kind: map\nstatus: done\nbranch_name: agent-2")
	write(".archive/agent-2-2-impl", "kind: loop\nstatus: done")
	write("lonely", "kind: map\nstatus: open")
	write("listed", "kind: map\nstatus: open\nslices:\n  - epic: listed-impl\n    branch: custom")
	write("listed-impl", "kind: loop\nstatus: open")
	write(".archive/orphan-impl", "kind: loop\nstatus: done")
	// A live Design must not pair with an archived impl epic of its name.
	write("cross", "kind: map\nstatus: open")
	write(".archive/cross-impl", "kind: loop\nstatus: done")
	write(".aged-out/2026-01/aged", "kind: map\nstatus: done")
	write(".aged-out/2026-01/aged-impl", "kind: loop\nstatus: done")

	changes, err := BackfillSlices(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 3 {
		t.Fatalf("first run made %d changes, want 3: %v", len(changes), changes)
	}
	want := map[string][]slices.Entry{
		"live":                   {{Epic: "live-impl", Branch: "live-impl"}},
		".archive/old":           {{Epic: "old-impl", Branch: "old-impl"}},
		".archive/agent-2-2":     {{Epic: "agent-2-2-impl", Branch: "agent-2-impl"}},
		"listed":                 {{Epic: "listed-impl", Branch: "custom"}},
		"lonely":                 nil,
		"cross":                  nil,
		".aged-out/2026-01/aged": nil,
	}
	for dir, entries := range want {
		got := tickets.LoadEpicTicketMD(filepath.Join(root, dir)).Slices
		if len(got) != len(entries) || (len(got) > 0 && !reflect.DeepEqual(got[0], entries[0])) {
			t.Errorf("%s: slices = %v, want %v", dir, got, entries)
		}
	}

	again, err := BackfillSlices(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Errorf("rerun made changes: %v", again)
	}
}
