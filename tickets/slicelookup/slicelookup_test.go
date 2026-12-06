package slicelookup

import (
	"os"
	"path/filepath"
	"testing"
)

func twoSliceProject(t *testing.T) string {
	t.Helper()
	p := t.TempDir()
	for epic, entry := range map[string]string{
		"two":        "kind: map\nslices:\n  - epic: two-impl\n  - epic: two-part-2\n",
		"two-impl":   "status: open\n",
		"two-part-2": "status: open\n",
		"lone":       "status: open\n",
		"fresh":      "kind: map\n",
	} {
		if err := os.MkdirAll(filepath.Join(p, epic), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, epic, "ticket.md"), []byte("---\n"+entry+"---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func TestDesignOrSelf_SecondSliceResolvesToItsDesign(t *testing.T) {
	p := twoSliceProject(t)
	for epic, want := range map[string]string{"two-part-2": "two", "two-impl": "two", "fresh-impl": "fresh", "lone": "lone", "two": "two"} {
		if got, err := DesignOrSelf(p, epic); err != nil || got != want {
			t.Errorf("DesignOrSelf(%q) = %q, %v, want %q", epic, got, err, want)
		}
	}
}

func TestFirstOf_ListedAndUnlisted(t *testing.T) {
	p := twoSliceProject(t)
	for design, want := range map[string]string{"two": "two-impl", "fresh": "fresh-impl", "lone": ""} {
		if got, ok, err := FirstOf(p, design); err != nil || ok != (want != "") || got != want {
			t.Errorf("FirstOf(%q) = %q, %v, %v, want %q", design, got, ok, err, want)
		}
	}
}

func TestListedIn_ReadsOnlyTheGivenDirectory(t *testing.T) {
	p := twoSliceProject(t)
	if got, ok, err := ListedIn(p, "two-part-2"); err != nil || !ok || got != "two" {
		t.Errorf("ListedIn = %q, %v, %v", got, ok, err)
	}
	if _, ok, _ := ListedIn(p, "fresh-impl"); ok {
		t.Error("ListedIn answered a not-yet-listed first Slice")
	}
}
