package recovery

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestScanReporterHook_FilesAFollowUpFromTheNamedEpicAndRemovesTheFile(t *testing.T) {
	t.Parallel()
	rec, store := repeatFixture(t)
	dir := t.TempDir()
	hook := filepath.Join(dir, ReporterHookFile)
	if err := os.WriteFile(hook, []byte("proj:epic-a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := len(followUpTickets(t, store))

	rec.ScanReporterHook(dir)

	got := followUpTickets(t, store)
	if len(got) != before+1 {
		t.Fatalf("%d follow-ups, want %d", len(got), before+1)
	}
	if last := got[len(got)-1]; !slices.Equal(last.SourceEpics, []string{"proj:epic-a"}) {
		t.Errorf("source epics = %v, want [proj:epic-a]", last.SourceEpics)
	}
	if _, err := os.Stat(hook); !os.IsNotExist(err) {
		t.Errorf("hook file still there: %v", err)
	}
}

func TestScanReporterHook_WithoutADirOrAFileFilesNothing(t *testing.T) {
	t.Parallel()
	rec, store := repeatFixture(t)
	before := len(followUpTickets(t, store))

	rec.ScanReporterHook("")
	rec.ScanReporterHook(t.TempDir())

	if n := len(followUpTickets(t, store)); n != before {
		t.Errorf("%d follow-ups, want %d", n, before)
	}
}
