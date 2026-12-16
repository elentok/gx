package epicwrite

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/tickets"
)

func TestSetEpicBlockersNoOpWritesNothing(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "e", "ticket.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("---\nkind: loop\nstatus: open\nblocked_by: [a]\nremovable_blockers: [a]\n---\n\n# e\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	changed, err := SetEpicBlockers(path, []string{"a"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Error("changed = true, want false")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(old) {
		t.Errorf("mtime = %v, want untouched %v", info.ModTime(), old)
	}
}

func TestSetEpicBlockers(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		stored     string
		refs       []string
		gxAdded    []string
		untag      []string
		wantBlocks []string
		wantTags   []string
	}{
		{name: "removal prunes the tag", stored: "blocked_by: [a, b]\nremovable_blockers: [a]\n", refs: []string{"b"}, wantBlocks: []string{"b"}},
		{name: "re-adding after removal stays untagged", stored: "blocked_by: [b]\n", refs: []string{"b", "a"}, wantBlocks: []string{"b", "a"}},
		{name: "a still-present tagged ref keeps its tag", stored: "blocked_by: [a]\nremovable_blockers: [a]\n", refs: []string{"a", "c"}, wantBlocks: []string{"a", "c"}, wantTags: []string{"a"}},
		{name: "gx-added refs are tagged", stored: "blocked_by: [b]\n", refs: []string{"b", "a"}, gxAdded: []string{"a"}, wantBlocks: []string{"b", "a"}, wantTags: []string{"a"}},
		{name: "untag keeps the ref and drops the tag", stored: "blocked_by: [a]\nremovable_blockers: [a]\n", refs: []string{"a"}, untag: []string{"a"}, wantBlocks: []string{"a"}},
		{name: "an empty list writes []", stored: "blocked_by: [a]\nremovable_blockers: [a]\n", refs: nil, wantBlocks: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "e", "ticket.md")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("---\nkind: loop\nstatus: open\n"+tt.stored+"---\n\n# e\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			changed, err := SetEpicBlockers(path, tt.refs, tt.gxAdded, tt.untag)
			if err != nil {
				t.Fatal(err)
			}
			if !changed {
				t.Error("changed = false, want true")
			}
			got := tickets.LoadEpicTicketMD(filepath.Dir(path))
			if !slices.Equal(got.BlockedBy, tt.wantBlocks) {
				t.Errorf("blocked_by = %v, want %v", got.BlockedBy, tt.wantBlocks)
			}
			if !slices.Equal(got.RemovableBlockers, tt.wantTags) {
				t.Errorf("removable_blockers = %v, want %v", got.RemovableBlockers, tt.wantTags)
			}
			if tt.refs == nil {
				raw, _ := os.ReadFile(path)
				if !strings.Contains(string(raw), "blocked_by: []") {
					t.Errorf("ticket.md = %q, want blocked_by: []", raw)
				}
			}
		})
	}
}
