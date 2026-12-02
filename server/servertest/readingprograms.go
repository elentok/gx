package servertest

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server"
)

// readingScripts are the fake programs a limits reading runs; each gives a
// canned successful answer.
var readingScripts = map[string]string{
	"claude": `#!/bin/sh
cat <<'EOF'
{"type":"assistant","usage_report":{"rate_limits":{"limits":[{"kind":"session","percent":41,"resets_at":"2026-12-01T20:20:00+00:00"},{"kind":"weekly_all","percent":5,"resets_at":"2026-12-05T12:00:00+00:00"}]}}}
EOF
`,
	"codex": `#!/bin/sh
read -r init
read -r initialized
read -r request
echo '{"id":2,"result":{"rateLimits":{"primary":{"usedPercent":12,"windowDurationMins":300,"resetsAt":1796156400},"secondary":{"usedPercent":7,"windowDurationMins":10080,"resetsAt":1796472000}}}}'
`,
}

var (
	readingProgramsOnce sync.Once
	readingProgramsBin  string // dir holding the fake "claude" and "codex"
	readingProgramsErr  error
)

// readingProgramsDir writes the fake reading programs once per package run;
// RemoveFakeCodex deletes them.
func readingProgramsDir(t *testing.T) string {
	t.Helper()
	readingProgramsOnce.Do(func() {
		readingProgramsBin, readingProgramsErr = os.MkdirTemp("", "readingprograms-")
		if readingProgramsErr != nil {
			return
		}
		for name, script := range readingScripts {
			if readingProgramsErr = os.WriteFile(filepath.Join(readingProgramsBin, name), []byte(script), 0o755); readingProgramsErr != nil {
				return
			}
		}
	})
	if readingProgramsErr != nil {
		t.Fatalf("write fake reading programs: %v", readingProgramsErr)
	}
	return readingProgramsBin
}

// WithReadingPrograms puts fake claude and codex reading programs first on the
// server's PATH. Its lookup never finds the machine's real ones, so a program
// named in leftOut is missing.
func WithReadingPrograms(t *testing.T, leftOut ...string) func(*server.Config) {
	t.Helper()
	dir := readingProgramsDir(t)
	return func(c *server.Config) {
		path := dir + string(os.PathListSeparator) + harness.LookupEnv(c.Env, "PATH")
		c.Env = append(c.Env, "PATH="+path)
		c.LookPath = func(file string) (string, error) {
			if _, fake := readingScripts[file]; !fake {
				return (&Programs{}).LookPath(file)
			}
			if slices.Contains(leftOut, file) {
				return "", errors.New(file + ": not found")
			}
			return filepath.Join(dir, file), nil
		}
	}
}
