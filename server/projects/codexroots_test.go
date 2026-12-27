package projects

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elentok/gx/server/settings"
)

// Both the chat and loop launches (CodexRoots) and the conflict resolver (the
// deps the registry builds) get the docs folder.
func TestCodexRootsGrantTheDocsFolder(t *testing.T) {
	t.Parallel()
	for name, rootsOf := range map[string]func(p *Registry, override string) []string{
		"launch": func(p *Registry, override string) []string {
			return p.CodexRoots("proj", override)
		},
		"conflict resolver": func(p *Registry, override string) []string {
			return p.DefaultDeps().CodexRoots(t.TempDir(), []string{override})
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			home, data, state, store := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
			set := &settings.Holder{}
			set.Store(&settings.Settings{})
			registry := NewRegistry(func() Env {
				return Env{TicketStore: store, Env: []string{"HOME=" + home, "XDG_STATE_HOME=" + state, "XDG_DATA_HOME=" + home}}
			}, nil, nil, set, nil, nil, nil)

			roots := rootsOf(registry, "XDG_DATA_HOME="+data)

			docs := filepath.Join(data, "gx", "docs")
			if !slices.Contains(roots, docs) {
				t.Errorf("roots %v missing the docs folder %s", roots, docs)
			}
			if info, err := os.Stat(docs); err != nil || !info.IsDir() {
				t.Errorf("docs folder was not created: %v", err)
			}
			if slices.Contains(roots, filepath.Join(docs, ".git")) {
				t.Errorf("roots %v grant the docs repo's .git", roots)
			}
		})
	}
}
