package followuplist

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeAged(t *testing.T, path, status string, age time.Duration) {
	t.Helper()
	body := []byte("---\nid: \"01\"\nstatus: " + status + "\ntype: implement\n---\n\n# t\n")
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatal(err)
	}
	when := time.Now().Add(-age)
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatal(err)
	}
}

func TestParseCache_ServesAnUnchangedFileAndSeesAChange(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "01-a.md")
	writeAged(t, path, "open", time.Hour)
	var c parseCache
	first, err := c.parse(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.entries[path]; !ok {
		t.Fatal("an hour-old file was not cached")
	}
	// A status change alters the size, so the entry is dropped.
	writeAged(t, path, "draft", time.Hour)
	second, err := c.parse(path)
	if err != nil {
		t.Fatal(err)
	}
	if first.Status == second.Status {
		t.Errorf("status stayed %q after the file changed", second.Status)
	}
}

func TestParseCache_DoesNotCacheAFreshFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "01-a.md")
	writeAged(t, path, "open", 0)
	var c parseCache
	if _, err := c.parse(path); err != nil {
		t.Fatal(err)
	}
	if len(c.entries) != 0 {
		t.Errorf("entries = %d, want a just-written file read again next time", len(c.entries))
	}
}
