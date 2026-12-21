package settings_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
)

func tabEnvState(t *testing.T, path string) (env []string, tabEnvLeft bool) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Server map[string]json.RawMessage `json:"server"`
		Agents struct {
			Env []string `json:"env"`
		} `json:"agents"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	_, tabEnvLeft = doc.Server["tab-env"]
	return doc.Agents.Env, tabEnvLeft
}

func countLog(t *testing.T, stateDir, needle string) int {
	t.Helper()
	log, err := os.ReadFile(server.LogPath(stateDir))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(log), needle)
}

func TestReload_SkippedTabEnvLogsOnceWhileTheListIsUnchanged(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	servertest.WriteConfig(t, path, store, map[string]any{
		"server": map[string]any{"tab-env": []string{"A=1", "NOEQ"}},
	})
	// The atomic write needs the directory: without it the entry stays in the file.
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	h := servertest.StartWithStore(t, store, servertest.WithConfigFile(path))
	reload(t, h)
	afterFirst := countLog(t, h.StateDir, `"entry":"NOEQ"`)
	reload(t, h)
	if n := countLog(t, h.StateDir, `"entry":"NOEQ"`); n != afterFirst {
		t.Errorf("an unchanged list logged again: %d lines, want %d", n, afterFirst)
	}

	changed := `{"server":{"tab-env":["A=1","OTHER"]}}`
	if err := os.WriteFile(path, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	reload(t, h)
	if n := countLog(t, h.StateDir, `"entry":"OTHER"`); n != 1 {
		t.Errorf("log lines for OTHER = %d, want 1", n)
	}
}

func TestStartupAndReload_MigrateTabEnvIntoAgentsEnv(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	path := filepath.Join(t.TempDir(), "config.json")
	servertest.WriteConfig(t, path, store, map[string]any{
		"server": map[string]any{"tab-env": []string{"A=1", "NOEQ", "GX_X=1", "A=2"}},
	})

	h := servertest.StartWithStore(t, store, servertest.WithConfigFile(path))

	if env, left := tabEnvState(t, path); left || !slices.Equal(env, []string{"A=2"}) {
		t.Errorf("after start: env=%v tab-env left=%v", env, left)
	}
	for _, entry := range []string{"NOEQ", "GX_X=1"} {
		if n := countLog(t, h.StateDir, `"entry":"`+entry+`"`); n != 1 {
			t.Errorf("log lines for %s = %d, want 1", entry, n)
		}
	}

	old := `{"server":{"tab-env":["B=1","BAD"]},"agents":{"env":["A=2"]}}`
	if err := os.WriteFile(path, []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	reload(t, h)
	if env, left := tabEnvState(t, path); left || !slices.Equal(env, []string{"A=2", "B=1"}) {
		t.Errorf("after reload: env=%v tab-env left=%v", env, left)
	}
	if n := countLog(t, h.StateDir, `"entry":"BAD"`); n != 1 {
		t.Errorf("log lines for BAD = %d, want 1", n)
	}
}
