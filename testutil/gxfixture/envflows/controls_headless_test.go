package envflows

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/testutil"
)

func shell(t *testing.T, name string, args ...string) {
	t.Helper()
	if out, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
}

// Large: the env override could be lost across a server restart, which needs a real server restart.
func TestEnvVars_RestartedServerRunsHeadlessWithTheOverride(t *testing.T) {
	t.Parallel()
	r := start(t)
	t.Cleanup(func() {
		if !t.Failed() {
			return
		}
		if data, err := os.ReadFile(r.LogFile); err == nil {
			t.Logf("server log tail:\n%s", data[max(0, len(data)-4000):])
		}
		_ = filepath.WalkDir(r.Root(), func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && d.Name() == "stderr.log" {
				data, _ := os.ReadFile(p)
				t.Logf("%s:\n%s", p, data)
			}
			return nil
		})
		if out, err := r.TryGx(t, "tickets", "history", "web-app:build-claude/01"); err == nil {
			t.Logf("history:\n%s", out)
		}
	})
	server := filepath.Join(r.MigrateDir, "server")
	// settings-set needs a live server, so it runs before the kill.
	r.Gx(t, "server", "settings-set", "--set", "agent-runner=headless")
	shell(t, server, "kill")
	if err := os.WriteFile(filepath.Join(r.MigrateDir, "override"), []byte("export GX_ENVFLOWS_OVERRIDE=from-override\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	shell(t, server, "start")
	testutil.WaitFor(t, 15*time.Second, "the restarted server answers", func() bool {
		_, err := r.TryGx(t, "server", "snapshot", "--json")
		return err == nil
	})
	r.Gx(t, "server", "queue", "add", "web-app:build-claude")
	got := r.waitLaunches(t, 1)[0]
	if !slices.Contains(got.Args, "--input-format") {
		t.Errorf("args %v, want a headless launch (--input-format)", got.Args)
	}
	if got.Env["GX_ENVFLOWS_OVERRIDE"] != "from-override" {
		t.Errorf("GX_ENVFLOWS_OVERRIDE = %q, want from-override", got.Env["GX_ENVFLOWS_OVERRIDE"])
	}
}
