package migrations

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runRemovableBlockers(t *testing.T, root string) int {
	t.Helper()
	r := &Registry{}
	for _, s := range Default.steps {
		if s.Name == "removable-blockers" {
			r.Register(s)
		}
	}
	changes, _, err := r.Run(Env{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	return len(changes)
}

func writeEpic(t *testing.T, root, name, body string) string {
	t.Helper()
	path := filepath.Join(root, name, "ticket.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRemovableBlockers_RenamesKeyKeepingOrder(t *testing.T) {
	root := t.TempDir()
	path := writeEpic(t, root, "e", "---\nstatus: open\ngx_blocked_by: [a, b]\n---\n# E\n\ngx_blocked_by: body text\n")
	if got := runRemovableBlockers(t, root); got != 1 {
		t.Fatalf("changes = %d, want 1", got)
	}
	data, _ := os.ReadFile(path)
	want := "---\nstatus: open\nremovable_blockers: [a, b]\n---\n# E\n\ngx_blocked_by: body text\n"
	if string(data) != want {
		t.Errorf("file = %q, want %q", data, want)
	}
}

func TestRemovableBlockers_SecondRunChangesNothing(t *testing.T) {
	root := t.TempDir()
	path := writeEpic(t, root, "e", "---\ngx_blocked_by:\n  - a\n  - b\n---\n# E\n")
	runRemovableBlockers(t, root)
	first, _ := os.ReadFile(path)
	if got := runRemovableBlockers(t, root); got != 0 {
		t.Errorf("second run changes = %d, want 0", got)
	}
	second, _ := os.ReadFile(path)
	if string(first) != string(second) || !strings.Contains(string(second), "removable_blockers:\n  - a\n  - b\n") {
		t.Errorf("file after two runs = %q", second)
	}
}

func TestRemovableBlockers_EpicWithoutKeyUntouched(t *testing.T) {
	root := t.TempDir()
	body := "---\nstatus: open\n---\n# E\n"
	path := writeEpic(t, root, "e", body)
	if got := runRemovableBlockers(t, root); got != 0 {
		t.Errorf("changes = %d, want 0", got)
	}
	data, _ := os.ReadFile(path)
	if string(data) != body {
		t.Errorf("file = %q, want unchanged", data)
	}
}
