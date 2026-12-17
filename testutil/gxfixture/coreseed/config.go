// Package coreseed holds the fixture's seeding code that needs only paths and
// values, so the main package keeps thin methods that pass them in.
package coreseed

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// WriteConfig writes the fixture's config. overrides are `dotted.key=<json>`
// entries (a value that is not JSON is a string) set over the defaults.
func WriteConfig(root string, port, recentlyFinished int, overrides []string) error {
	dir := filepath.Join(root, "home", ".config", "gx")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	server := map[string]any{"watch-config": false, "web": map[string]any{"listen": fmt.Sprintf("127.0.0.1:%d", port)}}
	if recentlyFinished > 0 {
		server["recently-finished"] = recentlyFinished
	}
	// A wait shorter than a loaded fake's first turn reads as an undelivered
	// prompt: the runner kills the agent mid-finish and relaunches it.
	cfg := map[string]any{"agent-runner": "pty", "runner-wait": "2s", "server": server,
		// A fixture is a new install; `--config notification-kinds-migrated=null`
		// drops the marker to show the upgrade lists.
		"notification-kinds-migrated": true}
	for _, kv := range overrides {
		key, raw, ok := strings.Cut(kv, "=")
		if !ok || key == "" {
			return fmt.Errorf("--config %q: want key=value", kv)
		}
		var val any
		if json.Unmarshal([]byte(raw), &val) != nil {
			val = raw
		}
		node := cfg
		parts := strings.Split(key, ".")
		for _, p := range parts[:len(parts)-1] {
			next, ok := node[p].(map[string]any)
			if !ok {
				next = map[string]any{}
				node[p] = next
			}
			node = next
		}
		node[parts[len(parts)-1]] = val
	}
	if cfg["notification-kinds-migrated"] == nil {
		delete(cfg, "notification-kinds-migrated")
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "config.json"), data, 0o644)
}

// RunGx runs the gx binary from dir and returns its combined output.
func RunGx(gx string, env []string, dir string, args []string) ([]byte, error) {
	cmd := exec.Command(gx, args...)
	cmd.Dir, cmd.Env = dir, env
	return cmd.CombinedOutput()
}
