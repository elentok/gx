package migrations

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/spendcollect"
	"github.com/elentok/gx/testutil/spendseed"
)

// TestSpendSeed shows the generator and the startup fill agree: every seeded
// transcript and rollout ends up in the store once, also after a second run.
func TestSpendSeed(t *testing.T) {
	dirs, root, _ := attrStore(t)
	home, err := dirs.Home()
	if err != nil {
		t.Fatal(err)
	}
	cfg := spendseed.Small(7, time.Date(2026, 3, 6, 0, 0, 0, 0, time.UTC))
	counts, err := cfg.WriteFiles(home)
	if err != nil {
		t.Fatal(err)
	}
	env := Env{Dirs: dirs, Root: root, LookupRoot: root, StateDir: filepath.Join(t.TempDir(), "state")}
	if err := os.MkdirAll(env.StateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	s := openSpend(t, env)

	fill := func() int {
		t.Helper()
		// The marker makes the second step run a no-op, so remove it: the
		// fill itself must not add a record twice.
		os.Remove(filepath.Join(env.StateDir, spendDoneFile))
		if err := runSpendImport(t, env); err != nil {
			t.Fatal(err)
		}
		if err := spendcollect.FillCodex(filepath.Join(home, ".codex"), s, time.Local, nil, spendcollect.ProjectEvidence{}); err != nil {
			t.Fatal(err)
		}
		n, err := s.Count()
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	want := counts.Responses + counts.Requests
	if n := fill(); n != want {
		t.Fatalf("records after the first run = %d, want %d", n, want)
	}
	if n := fill(); n != want {
		t.Fatalf("records after the second run = %d, want %d", n, want)
	}
}
