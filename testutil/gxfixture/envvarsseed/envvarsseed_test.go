package envvarsseed

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHidePathNames_ShadowsOnlyTheDirectoriesThatHoldAName(t *testing.T) {
	holds, other := t.TempDir(), t.TempDir()
	for _, p := range []string{filepath.Join(holds, "make"), filepath.Join(holds, "go"), filepath.Join(holds, "tool"), filepath.Join(other, "sh")} {
		if err := os.WriteFile(p, nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	path := holds + string(os.PathListSeparator) + other
	got := filepath.SplitList(HidePathNames(path, t.TempDir(), "make", "go"))
	if len(got) != 2 || got[0] == holds || got[1] != other {
		t.Fatalf("PATH = %q, want a shadow of %s then %s", got, holds, other)
	}
	entries, err := os.ReadDir(got[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "tool" {
		t.Fatalf("shadow holds %v, want only tool", entries)
	}
	if link, err := os.Readlink(filepath.Join(got[0], "tool")); err != nil || link != filepath.Join(holds, "tool") {
		t.Errorf("tool links to %q (%v)", link, err)
	}
}
