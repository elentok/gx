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
	wantManifest := DraftManifestPath(filepath.Join(project, "two"))

	for _, epic := range []string{"two", "two-impl", "two-part-2"} {
		base, manifest := DesignDrafts(project, epic)
		if base != "two" || manifest != wantManifest {
			t.Errorf("DesignDrafts(%q) = %q, %q, want two, %q", epic, base, manifest, wantManifest)
		}
	}
	if base, manifest := DesignDrafts(project, "lone"); base != "lone" || manifest != "" {
		t.Errorf("DesignDrafts(lone) = %q, %q, want lone and no manifest", base, manifest)
	}
}
