package brief

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Not parallel: it swaps buildWeb.
func TestPrepareBase_PlaywrightInstallsThenBuildsTheBaseCheckout(t *testing.T) {
	dir := playwrightDir(t, true)
	root := filepath.Dir(dir)
	bin := t.TempDir()
	for path, content := range map[string]string{
		filepath.Join(dir, "pnpm-lock.yaml"): "",
		filepath.Join(bin, "pnpm"):           "#!/bin/sh\necho \"$PWD $*\" >installed\n",
	} {
		if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var builtAt []string
	installedFirst := false
	buildWeb = func(_ []string, at string, _ <-chan struct{}) error {
		builtAt = append(builtAt, at)
		_, err := os.Stat(filepath.Join(dir, "installed"))
		installedFirst = err == nil
		return nil
	}

	// From the root, the lockfile is found under webui/.
	err := PrepareBase(Playwright{}, Options{Dir: root, Args: []string{"a.e2e.ts"}, Env: []string{"PATH=" + bin}})

	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(builtAt, []string{root}) || !installedFirst {
		t.Errorf("built at %v (installed first: %v), want one build at %s after the install", builtAt, installedFirst, root)
	}
}
