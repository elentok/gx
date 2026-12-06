package ticketsreview

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReviewSpec_SecondSliceFindsTheDesignSpec(t *testing.T) {
	root, project := t.TempDir(), t.TempDir()
	for path, content := range map[string]string{
		filepath.Join(root, "docs", "specs", "two.md"):    "# spec\n",
		filepath.Join(project, "two", "ticket.md"):        "---\nkind: map\nslices:\n  - epic: two-impl\n    branch: two-impl\n  - epic: two-part-2\n    branch: two-part-2\n---\n",
		filepath.Join(project, "two-part-2", "ticket.md"): "---\nstatus: open\n---\n",
		filepath.Join(project, "other-impl", "ticket.md"): "---\nstatus: open\n---\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := reviewSpec(root, "two-part-2", filepath.Join(project, "two-part-2")), filepath.Join("docs", "specs", "two.md"); got != want {
		t.Errorf("two-part-2 spec = %q, want %q", got, want)
	}
	if got := reviewSpec(root, "other-impl", filepath.Join(project, "other-impl")); got == filepath.Join("docs", "specs", "other.md") {
		t.Errorf("other-impl found a spec: %q", got)
	}
}
