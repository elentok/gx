package servertest

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/brief"
)

// dumpEnv set to 1 prints a failed test's whole server log, not only its path.
const dumpEnv = "SERVERTEST_DUMP"

// reportServerLog copies the server log at logPath out of the harness's state
// dir, which goes with the test, and logs the path of the copy. Under `gx
// brief` the copy sits beside the run's log, else in the temp dir. The text
// stays out of the test output, where it buries the failure.
func reportServerLog(t testing.TB, logPath string, getenv func(string) string) {
	t.Helper()
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Logf("server log: %v", err)
		return
	}
	dir, name := "", "gx-server-*.log"
	if prefix := getenv(brief.EnvArtifactPrefix); prefix != "" {
		dir, name = filepath.Dir(prefix), filepath.Base(prefix)+"-server-*.log"
	}
	if kept, err := keepLog(dir, name, data); err != nil {
		t.Logf("server log not kept: %v", err)
	} else {
		t.Logf("server log: %s", kept)
	}
	if getenv(dumpEnv) == "1" {
		t.Logf("server log text:\n%s", data)
	}
}

// keepLog writes data to a new file in dir (the temp dir when empty).
func keepLog(dir, name string, data []byte) (string, error) {
	f, err := os.CreateTemp(dir, name)
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	return f.Name(), errors.Join(err, f.Close())
}
