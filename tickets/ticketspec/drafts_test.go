package ticketspec

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDesignDrafts_SameDesignForTheDesignAndEverySlice(t *testing.T) {
	project := t.TempDir()
	write := func(epic, fm string) {
		dir := filepath.Join(project, epic)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "ticket.md"), []byte(fm), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("two", "---\nkind: map\nslices:\n  - epic: two-impl\n    branch: two-impl\n  - epic: two-part-2\n    branch: two-part-2\n---\n")
	write("two-part-2", "---\nstatus: open\n---\n")
	write("lone", "---\nstatus: open\n---\n")
	write("listed", "---\nkind: map\nslices:\n  - epic: listed-impl-1\n    branch: b\n---\n")
	write("planned", "---\nkind: map\n---\n")
	write("planned/drafts", "")
	if err := os.WriteFile(DraftManifestPath(filepath.Join(project, "planned")), []byte("slices:\n    - epic: planned-impl-1\ntickets: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for epic, design := range map[string]string{
		"two": "two", "two-impl": "two", "two-part-2": "two",
		"listed-impl": "listed", "planned-impl": "planned", "planned-impl-1": "planned",
	} {
		wantManifest := DraftManifestPath(filepath.Join(project, design))
		base, manifest := DesignDrafts(project, epic)
		if base != design || manifest != wantManifest {
			t.Errorf("DesignDrafts(%q) = %q, %q, want %s, %q", epic, base, manifest, design, wantManifest)
		}
	}
	if base, manifest := DesignDrafts(project, "lone"); base != "lone" || manifest != "" {
		t.Errorf("DesignDrafts(lone) = %q, %q, want lone and no manifest", base, manifest)
	}
}
