package claudefake

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

var (
	buildOnce sync.Once
	binDir    string
	buildErr  error
)

// Warm builds both programs, for a TestMain, so no test's own time pays for the
// cold compile.
func Warm() { build() }

// bins returns the directory holding the built claude and security. They are
// built once per test run.
func bins(t testing.TB) string {
	t.Helper()
	build()
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return binDir
}

func build() {
	buildOnce.Do(func() {
		if binDir, buildErr = os.MkdirTemp("", "claudefake"); buildErr != nil {
			return
		}
		for name, pkg := range map[string]string{
			"claude":   "github.com/elentok/gx/testutil/agentfake/cmd/fakeclaude",
			"security": "github.com/elentok/gx/testutil/claudefake/cmd/security",
		} {
			cmd := exec.Command("go", "build", "-o", filepath.Join(binDir, name), pkg)
			cmd.Env = os.Environ()
			if out, err := cmd.CombinedOutput(); err != nil {
				buildErr = fmt.Errorf("build fake %s: %w\n%s", name, err, out)
				return
			}
		}
	})
}
