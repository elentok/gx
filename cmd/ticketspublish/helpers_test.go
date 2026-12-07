package ticketspublish

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func publishOut(d Deps) string { return d.Stdout.(*bytes.Buffer).String() }

// mustPublish publishes the manifest into mine:e and fails the test on error.
func mustPublish(t *testing.T, d Deps, manifest string, extra ...string) {
	t.Helper()
	if err := execute(t, append([]string{"tickets", "publish", "mine:e", "--manifest", manifest}, extra...), d); err != nil {
		t.Fatalf("publish: %v\n%s", err, publishOut(d))
	}
}

func noEpic(t *testing.T, project string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(project, "e")); !os.IsNotExist(err) {
		t.Errorf("epic left behind: %v", err)
	}
}

// existingEpic gives project an open loop epic "e" holding ticket 01-old.
func existingEpic(t *testing.T, project string) {
	t.Helper()
	writeEpicTicket(t, project, "e", "01-old.md", ticketFrontmatter("01", ""))
	if err := os.WriteFile(filepath.Join(project, "e", "ticket.md"), []byte("---\nkind: loop\nstatus: open\n---\n\n# e\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}
