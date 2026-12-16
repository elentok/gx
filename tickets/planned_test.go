package tickets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sliceslist "github.com/elentok/gx/tickets/slices"
)

func TestLoader_Planned(t *testing.T) {
	const manifest = "slices:\n  - epic: des-impl-1\n  - epic: des-impl-2\ntickets: []\n"

	t.Run("live Design reads its manifest, and none once the folder is gone", func(t *testing.T) {
		root := t.TempDir()
		writeDesign(t, root, "des", noSlices)
		writeFileAt(t, sliceslist.ManifestPath(filepath.Join(root, "des")), manifest)
		got := LoadEpic(root, "des")
		if len(got.Planned) != 2 || got.Planned[0].Epic != "des-impl-1" || got.PlannedErr != "" {
			t.Fatalf("Planned = %+v, PlannedErr = %q", got.Planned, got.PlannedErr)
		}
		if err := os.RemoveAll(filepath.Join(root, "des", sliceslist.DraftsDir)); err != nil {
			t.Fatal(err)
		}
		got = LoadEpic(root, "des")
		if len(got.Planned) != 0 || got.PlannedErr != "" {
			t.Fatalf("Planned = %+v, PlannedErr = %q, want none", got.Planned, got.PlannedErr)
		}
	})

	t.Run("a bad manifest sets PlannedErr and ValidateProject reports it", func(t *testing.T) {
		root := t.TempDir()
		writeDesign(t, root, "des", noSlices)
		writeFileAt(t, sliceslist.ManifestPath(filepath.Join(root, "des")), "slices: [oops\n")
		got := LoadEpic(root, "des")
		if got.PlannedErr == "" || len(got.Planned) != 0 {
			t.Fatalf("Planned = %+v, PlannedErr = %q", got.Planned, got.PlannedErr)
		}
		err := ValidateProject(root)
		if err == nil || !strings.Contains(err.Error(), "draft manifest") {
			t.Fatalf("ValidateProject = %v, want the manifest error", err)
		}
	})

	t.Run("an archived Design sees a changed manifest", func(t *testing.T) {
		root := t.TempDir()
		archive := filepath.Join(root, ".archive")
		writeDesign(t, archive, "old", noSlices)
		path := sliceslist.ManifestPath(filepath.Join(archive, "old"))
		writeFileAt(t, path, "slices:\n  - epic: old-impl-1\ntickets: []\n")
		first, err := LoadArchivedMeta(root)
		if err != nil || len(first) != 1 || len(first[0].Planned) != 1 {
			t.Fatalf("first = %+v, %v", first, err)
		}
		// Same size, so only the mtime tells; a distinct mtime keeps this off the clock.
		writeFileAt(t, path, "slices:\n  - epic: old-impl-2\ntickets: []\n")
		later := time.Now().Add(time.Hour)
		if err := os.Chtimes(path, later, later); err != nil {
			t.Fatal(err)
		}
		second, err := LoadArchivedMeta(root)
		if err != nil || len(second) != 1 || len(second[0].Planned) != 1 || second[0].Planned[0].Epic != "old-impl-2" {
			t.Fatalf("second = %+v, %v", second, err)
		}
	})
}
