package servertest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWithReadingPrograms(t *testing.T) {
	t.Run("fakes are first on PATH and found", func(t *testing.T) {
		h := Start(t, WithReadingPrograms(t))
		first := filepath.SplitList(h.Env("PATH"))[0]
		for _, name := range []string{"claude", "codex"} {
			want := filepath.Join(first, name)
			if info, err := os.Stat(want); err != nil || info.Mode()&0o111 == 0 {
				t.Errorf("%s in the first PATH dir: %v, want an executable", name, err)
			}
			if got, err := h.cfg.LookPath(name); err != nil || got != want {
				t.Errorf("LookPath(%s) = %q, %v, want %q", name, got, err, want)
			}
		}
		if _, err := h.cfg.LookPath("git"); err != nil {
			t.Errorf("LookPath(git) = %v, want the default lookup", err)
		}
	})

	t.Run("codex left out", func(t *testing.T) {
		h := Start(t, WithReadingPrograms(t, "codex"))
		if got, err := h.cfg.LookPath("codex"); err == nil {
			t.Errorf("LookPath(codex) = %q, want an error", got)
		}
		if _, err := h.cfg.LookPath("claude"); err != nil {
			t.Errorf("LookPath(claude) = %v, want found", err)
		}
	})
}
