package ticketmigrate

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/tickets"
)

const (
	mapFM  = "kind: map\nstatus: open\nslices:\n  - epic: a-impl\n    branch: a-impl\n  - epic: a-part-2\n    branch: a-part-2\n"
	early  = "merged_at: 2026-01-01T00:00:00Z\n"
	later  = "merged_at: 2026-03-01T00:00:00Z\n"
	merged = "status: done\n"
)

func mapOf(root string) tickets.Epic { return tickets.LoadEpicTicketMD(filepath.Join(root, "a")) }

func TestMarkMapDone(t *testing.T) {
	t.Parallel()
	tm := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	tests := []struct {
		name     string
		setup    func(root string)
		mark     string
		wantDone bool
		wantAt   time.Time
		wantNote bool
	}{
		{
			name: "one Slice completes the map with its merged_at",
			setup: func(root string) {
				writeEpic(t, root, "a", "kind: map\nstatus: open\nslices:\n  - epic: a-impl\n    branch: a-impl\n", "# a\n")
				writeEpic(t, root, "a-impl", merged+early, "# i\n")
			},
			mark: "a-impl", wantDone: true, wantAt: tm("2026-01-01T00:00:00Z"), wantNote: true,
		},
		{
			name: "an unmerged Slice keeps the map open",
			setup: func(root string) {
				writeEpic(t, root, "a", mapFM, "# a\n")
				writeEpic(t, root, "a-impl", merged+early, "# i\n")
				writeEpic(t, root, "a-part-2", "status: open\n", "# p\n")
			},
			mark: "a-impl",
		},
		{
			name: "the last Slice completes the map with the latest merged_at, even when it merged earlier",
			setup: func(root string) {
				writeEpic(t, root, "a", mapFM, "# a\n")
				writeEpic(t, root, "a-impl", merged+later, "# i\n")
				writeEpic(t, root, "a-part-2", merged+early, "# p\n")
			},
			mark: "a-part-2", wantDone: true, wantAt: tm("2026-03-01T00:00:00Z"), wantNote: true,
		},
		{
			name: "a listed Slice with no epic does not count",
			setup: func(root string) {
				writeEpic(t, root, "a", mapFM, "# a\n")
				writeEpic(t, root, "a-impl", merged+early, "# i\n")
			},
			mark: "a-impl", wantDone: true, wantAt: tm("2026-01-01T00:00:00Z"), wantNote: true,
		},
		{
			name: "an archived Slice counts with its stored merged_at",
			setup: func(root string) {
				writeEpic(t, root, "a", mapFM, "# a\n")
				writeEpic(t, root, filepath.Join(".archive", "a-impl"), merged+later, "# i\n")
				writeEpic(t, root, "a-part-2", merged+early, "# p\n")
			},
			mark: "a-part-2", wantDone: true, wantAt: tm("2026-03-01T00:00:00Z"), wantNote: true,
		},
		{
			name: "an archived Slice is found by the reverse lookup",
			setup: func(root string) {
				writeEpic(t, root, "a", mapFM, "# a\n")
				writeEpic(t, root, "a-part-2", merged+early, "# p\n")
				writeEpic(t, root, filepath.Join(".archive", "a-impl"), merged+later, "# i\n")
			},
			mark: filepath.Join(".archive", "a-impl"), wantDone: true, wantAt: tm("2026-03-01T00:00:00Z"), wantNote: true,
		},
		{
			name: "an epic that is no Slice changes nothing",
			setup: func(root string) {
				writeEpic(t, root, "a", mapFM, "# a\n")
				writeEpic(t, root, "plain", merged+early, "# p\n")
			},
			mark: "plain",
		},
		{
			name: "a map already done with a merged_at changes nothing",
			setup: func(root string) {
				writeEpic(t, root, "a", "kind: map\nstatus: done\nmerged_at: 2026-02-01T00:00:00Z\nslices:\n  - epic: a-impl\n    branch: a-impl\n", "# a\n")
				writeEpic(t, root, "a-impl", merged+later, "# i\n")
			},
			mark: "a-impl", wantDone: true, wantAt: tm("2026-02-01T00:00:00Z"),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			tt.setup(root)
			change, err := MarkMapDone(filepath.Join(root, tt.mark), false)
			if err != nil {
				t.Fatal(err)
			}
			if (change != nil) != tt.wantNote {
				t.Errorf("change = %v, want reported %v", change, tt.wantNote)
			}
			m := mapOf(root)
			if (m.Status == "done") != tt.wantDone || !m.MergedAt.Equal(tt.wantAt) {
				t.Errorf("map = status %q merged_at %v, want done=%v at %v", m.Status, m.MergedAt, tt.wantDone, tt.wantAt)
			}
			again, err := MarkMapDone(filepath.Join(root, tt.mark), false)
			if err != nil || again != nil {
				t.Errorf("rerun = %v, %v, want no change", again, err)
			}
		})
	}
}

func TestMigrateMapDone_KeepsTheFrozenImplRule(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeEpic(t, root, "a", "kind: map\nstatus: open\n", "# a\n")
	writeEpic(t, root, "a-impl", merged+early, "# i\n")
	changes, err := MigrateMapDone(root, false)
	if err != nil || len(changes) != 1 {
		t.Fatalf("changes = %v, %v, want one", changes, err)
	}
	if m := mapOf(root); m.Status != "done" || m.MergedAt.IsZero() {
		t.Errorf("map = %q %v, want done with merged_at", m.Status, m.MergedAt)
	}
}
