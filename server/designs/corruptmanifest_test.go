package designs_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/designs"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/servertest"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

func TestDesignCtx_CorruptManifest(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "map", "01", "first", "")
	writeMapStep(t, store, "map", "create-tickets")
	f := startDesignsIn(t, store)
	env := func() projects.Env { return projects.Env{TicketStore: f.h.TicketStore} }
	w := designs.Worktrees{Projects: projects.NewRegistry(env, slog.Default(), nil, nil, nil, nil, nil)}

	if _, err := w.Path("proj", "map"); err != nil {
		t.Fatalf("missing manifest: err = %v, want none", err)
	}

	manifest := sliceslist.ManifestPath(filepath.Join(f.h.TicketStore, "proj", "map"))
	if err := os.MkdirAll(filepath.Dir(manifest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, []byte("slices: [\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Path("proj", "map"); err == nil || !strings.Contains(err.Error(), manifest) {
		t.Errorf("err = %v, want one naming %s", err, manifest)
	}
}
