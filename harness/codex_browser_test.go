package harness_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/harness"
)

func TestCodexHarness_UsesWritablePlaywrightDaemonDir(t *testing.T) {
	const daemonEnv = "PWTEST_DAEMON_SESSION_DIR"
	t.Setenv(daemonEnv, "")
	session := t.TempDir()
	h, err := harness.Lookup(harness.Codex)
	if err != nil {
		t.Fatal(err)
	}
	opts := harness.LaunchOptions{Env: harness.CodexSessionEnv(session)}
	resumed, ok := h.Resume("conversation", opts)
	if !ok {
		t.Fatal("Codex did not resume")
	}
	want := filepath.Join(session, "playwright-daemon")
	for _, command := range []harness.Command{h.Launch(opts), resumed} {
		if got := harness.LookupEnv(command.Env, daemonEnv); got != want {
			t.Errorf("Playwright daemon dir = %q, want %q", got, want)
		}
		if args := strings.Join(command.Args, " "); !strings.Contains(args, `"`+want+`"`) {
			t.Errorf("writable roots lack %q in %q", want, args)
		}
	}
	if info, err := os.Stat(want); err != nil || !info.IsDir() {
		t.Fatalf("Playwright daemon directory: %v, %v", info, err)
	}

	custom := t.TempDir()
	opts.Env = append(opts.Env, daemonEnv+"="+custom)
	if got := harness.LookupEnv(h.Launch(opts).Env, daemonEnv); got != custom {
		t.Errorf("explicit Playwright daemon dir = %q, want %q", got, custom)
	}
}
