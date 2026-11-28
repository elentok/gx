package servertest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/brief"
)

// logRecorder is a testing.TB whose Logf records instead of printing.
type logRecorder struct {
	testing.TB
	logs []string
}

func (r *logRecorder) Helper() {}

func (r *logRecorder) Logf(format string, args ...any) {
	r.logs = append(r.logs, fmt.Sprintf(format, args...))
}

func TestReportServerLog_PrintsOnlyThePathOfAKeptCopyUnlessDumpIsSet(t *testing.T) {
	t.Parallel()
	const line = "a line of the server log"
	for _, tc := range []struct {
		name, dump string
		wantText   bool
	}{
		{"default", "", false},
		{"dump", "1", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			logPath := filepath.Join(t.TempDir(), "server.log")
			if err := os.WriteFile(logPath, []byte(line+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			env := map[string]string{brief.EnvArtifactPrefix: filepath.Join(dir, "run"), dumpEnv: tc.dump}
			rec := &logRecorder{TB: t}
			reportServerLog(rec, logPath, func(k string) string { return env[k] })

			kept, err := filepath.Glob(filepath.Join(dir, "run-server-*.log"))
			if err != nil || len(kept) != 1 {
				t.Fatalf("kept logs = %q (err %v), want one", kept, err)
			}
			if got := ReadFile(t, kept[0]); got != line+"\n" {
				t.Errorf("kept log = %q, want %q", got, line+"\n")
			}
			out := strings.Join(rec.logs, "\n")
			if !strings.Contains(out, kept[0]) {
				t.Errorf("output = %q, want the kept path %s", out, kept[0])
			}
			if got := strings.Contains(out, line); got != tc.wantText {
				t.Errorf("output = %q, holds the log text = %t, want %t", out, got, tc.wantText)
			}
		})
	}
}
