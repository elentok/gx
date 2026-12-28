package notefiles

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/tickets"
)

func TestLaunchNoteFiles_LiveInTheStoreBesideTheEpic(t *testing.T) {
	t.Parallel()
	got := LaunchNoteFiles("/store/proj", tickets.Address{Project: "proj", Epic: "e", ID: "03"})
	if got.Note != "/store/proj/e/launch/03-note.md" || got.Prompt != "/store/proj/e/launch/03-prompt.md" {
		t.Errorf("files = %+v", got)
	}
}

func TestNoteFilesRemove_DropsBothAndToleratesMissing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	f := NoteFiles{Note: filepath.Join(dir, "n.md"), Prompt: filepath.Join(dir, "p.md")}
	if err := os.WriteFile(f.Note, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.Remove()
	f.Remove()
	for _, p := range []string{f.Note, f.Prompt} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s still there: %v", p, err)
		}
	}
}
