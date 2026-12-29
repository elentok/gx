package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil/gxfixture/coreseed"
	"github.com/elentok/gx/testutil/gxfixture/spec/standalone"
)

// Large: the seeded config could be rejected or misread, so pending_restart is wrong; only a live server loads it.
func TestSettingsScenario(t *testing.T) {
	t.Parallel()
	r := start(t, "settings")

	if code := r.Get(t, r.WebURL+"/v1/snapshot", true); code != 200 {
		t.Errorf("GET /v1/snapshot = %d, want 200", code)
	}

	raw, err := os.ReadFile(r.ConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	section := func(path ...string) map[string]any {
		var node any = cfg
		for _, p := range path {
			m, _ := node.(map[string]any)
			node = m[p]
		}
		m, _ := node.(map[string]any)
		return m
	}
	for name, got := range map[string]any{
		"execution-queue": section("execution-queue")["max-released-agents"],
		"budget":          section("budget")["soft-limit"],
		"notifications":   section("notifications", "telegram")["bot-token"],
		"server":          section("server")["recently-finished"],
		"agents":          section("agents", "sounds")["enabled"],
		"recovery":        section("recovery")["notify-hold"],
		"ticket-store":    section("ticket-store")["commit-debounce"],
	} {
		if got == nil {
			t.Errorf("config section %s has no non-default value:\n%s", name, raw)
		}
	}
	if section("notifications", "telegram")["chat-id"] == nil {
		t.Error("telegram chat-id not set")
	}
	if _, ok := section("notifications", "slack")["webhook-url"]; ok {
		t.Error("slack webhook-url is set, want it unset")
	}
	if _, ok := section("server", "web")["dev-frontend"]; ok {
		t.Error("server.web.dev-frontend (Dev mode) is set, want its default")
	}

	for key, want := range map[string]any{
		"execution-queue.max-agents-per-epic": 3.0,
		"execution-queue.max-one-off-agents":  2.0,
		"cpu-watchdog.threshold-percent":      40.0,
		"cpu-watchdog.sustain":                "45s",
		"cpu-watchdog.cooldown":               "20m",
		"watchdog.max-tree-processes":         300.0,
		"watchdog.interval":                   "2s",
		"watchdog.ulimit-headroom":            1500.0,
		"agents.claude.model":                 "opus",
		"agents.claude.light.model":           "haiku",
		"agents.claude.strongest.effort":      "max",
		"agents.codex.model":                  "gpt-5.5",
		"agents.codex.strongest.effort":       "xhigh",
		"agents.codex.light.effort":           "",
	} {
		parts := strings.Split(key, ".")
		got, ok := section(parts[:len(parts)-1]...)[parts[len(parts)-1]]
		if !ok || got != want {
			t.Errorf("config %s = %v (set=%v), want %v", key, got, ok, want)
		}
	}
	if _, ok := section("agents", "claude", "light")["effort"]; ok {
		t.Error("agents.claude.light.effort is set, want it unset")
	}

	store := filepath.Join(r.Root(), "data", "gx", "tickets")
	project := func(name string) (string, map[string]any) {
		body, err := os.ReadFile(filepath.Join(store, name, "project.json"))
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(body, &m); err != nil {
			t.Fatalf("%s project.json: %v\n%s", name, err, body)
		}
		return string(body), m
	}

	_, demo := project("demo")
	for _, key := range []string{"max-agents", "execution-queue", "agents", "disk-space", "checks"} {
		if demo[key] == nil {
			t.Errorf("demo project.json has no %q", key)
		}
	}
	if demo["evolve"] != false {
		t.Errorf("demo evolve = %v, want false", demo["evolve"])
	}
	demoAgents, _ := demo["agents"].(map[string]any)
	claude, _ := demoAgents["claude"].(map[string]any)
	codexLight, _ := demoAgents["codex"].(map[string]any)["light"].(map[string]any)
	if claude["model"] != "sonnet" {
		t.Errorf("demo agents.claude.model = %v, want sonnet", claude["model"])
	}
	if effort, ok := codexLight["effort"]; !ok || effort != "" {
		t.Errorf("demo agents.codex.light.effort = %v (set=%v), want \"\"", effort, ok)
	}
	if demoAgents["sounds"] == nil {
		t.Error("demo agents lost sounds")
	}
	slow := demo["checks"].(map[string]any)["test"].(map[string]any)["limits"].(map[string]any)["slow"]
	if m, ok := slow.(map[string]any); !ok || len(m) < 2 {
		t.Errorf("demo checks slow = %v, want a per-tool map", slow)
	}

	notesBody, _ := project("notes")
	if !strings.Contains(notesBody, standalone.NotesNotifications) {
		t.Errorf("notes project.json lost its notifications block:\n%s", notesBody)
	}

	_, plain := project("plain")
	for _, key := range []string{"max-agents", "evolve", "agents", "execution-queue", "notifications"} {
		if _, ok := plain[key]; ok {
			t.Errorf("plain project.json has %q, want a plain project", key)
		}
	}

	var page struct {
		PendingRestart []string `json:"pending_restart"`
	}
	if err := json.Unmarshal([]byte(r.Gx(t, "server", "settings", "--json")), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.PendingRestart) != 1 || page.PendingRestart[0] != "agent-runner" {
		t.Errorf("pending restart = %v, want [agent-runner]", page.PendingRestart)
	}
}

// A fixture is a new install (marked); `--config notification-kinds-migrated=null`
// drops the marker so the server loads the config as an upgrade.
func TestWriteConfig_KindsMarkerIsSetUnlessOverriddenToNull(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		overrides []string
		marked    bool
	}{
		"default":  {nil, true},
		"null":     {[]string{"notification-kinds-migrated=null"}, false},
		"explicit": {[]string{"notification-kinds-migrated=false"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := &fixture{root: t.TempDir()}
			if err := coreseed.WriteConfig(f.root, 1234, 0, tc.overrides); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(filepath.Join(f.root, "home", ".config", "gx", "config.json"))
			if err != nil {
				t.Fatal(err)
			}
			var cfg map[string]any
			if err := json.Unmarshal(raw, &cfg); err != nil {
				t.Fatal(err)
			}
			_, has := cfg["notification-kinds-migrated"]
			if has != tc.marked {
				t.Errorf("marker present = %v, want %v: %s", has, tc.marked, raw)
			}
		})
	}
}

// Large: --hide-codex could leave the fake codex on PATH; only a started fixture writes its bin folder.
func TestSettingsScenario_CodexOnPathUnlessHidden(t *testing.T) {
	t.Parallel()
	with := start(t, "settings")
	if _, err := os.Stat(filepath.Join(with.Root(), "bin", "codex")); err != nil {
		t.Errorf("settings: %v, want the fake codex on PATH", err)
	}
	hidden := startWith(t, "settings", nil, "--hide-codex")
	if _, err := os.Stat(filepath.Join(hidden.Root(), "bin", "codex")); !os.IsNotExist(err) {
		t.Errorf("settings --hide-codex: codex stat = %v, want not exist", err)
	}
}
