package agent

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/testutil"
)

// runAgentModelCmd runs `gx agent model tier` with cfg as the loaded config.
func runAgentModelCmd(t *testing.T, cfg config.Config, env map[string]string, cwd, tier string) string {
	t.Helper()
	var stdout bytes.Buffer
	d := agentTestDeps(&stdout, env)
	d.Getwd = func() (string, error) { return cwd, nil }
	d.LoadConfig = func() (config.Config, error) { return cfg, nil }
	if err := execute(t, []string{"agent", "model", tier}, d); err != nil {
		t.Fatalf("execute: %v", err)
	}
	return stdout.String()
}

func TestAgentModel_ClaudeDefaults(t *testing.T) {
	t.Parallel()
	cfg := config.Default()
	for tier, want := range map[string]string{"light": "haiku\n", "worker": "sonnet\n", "strongest": "opus\n"} {
		if got := runAgentModelCmd(t, cfg, nil, t.TempDir(), tier); got != want {
			t.Errorf("tier %s = %q, want %q", tier, got, want)
		}
	}
}

func TestAgentModel_ConfiguredValueIsPrintedAsWritten(t *testing.T) {
	t.Parallel()
	cfg := config.Default()
	cfg.Agents.Claude.Strongest.Model = "not-a-real-model"
	if got := runAgentModelCmd(t, cfg, nil, t.TempDir(), "strongest"); got != "not-a-real-model\n" {
		t.Errorf("got %q", got)
	}
}

func TestAgentModel_ClaudeFullIDPrintsFamilyAlias(t *testing.T) {
	t.Parallel()
	for configured, want := range map[string]string{
		"claude-opus-5-5":   "opus",
		"claude-sonnet-5-5": "sonnet",
		"claude-haiku-5-5":  "haiku",
		"claude-fable-5-2":  "fable",
		"sonnet":            "sonnet",
		"claude-nova-1":     "claude-nova-1",
	} {
		cfg := config.Default()
		cfg.Agents.Claude.Model = configured
		if got := runAgentModelCmd(t, cfg, nil, t.TempDir(), "worker"); got != want+"\n" {
			t.Errorf("%s = %q, want %q", configured, got, want)
		}
	}
}

func TestAgentModel_CodexClaudeIDIsUnchanged(t *testing.T) {
	t.Parallel()
	cfg := config.Default()
	cfg.Agents.Codex.Model = "claude-opus-5-5"
	cfg.Agents.Codex.Effort = ""
	got := runAgentModelCmd(t, cfg, map[string]string{"GX_AGENT": "codex"}, t.TempDir(), "worker")
	if got != "claude-opus-5-5\n" {
		t.Errorf("got %q, want the configured name", got)
	}
}

func TestAgentModel_GXAgentCodexPrintsCodexSlug(t *testing.T) {
	t.Parallel()
	cfg := config.Default()
	got := runAgentModelCmd(t, cfg, map[string]string{"GX_AGENT": "codex"}, t.TempDir(), "light")
	if want := cfg.Agents.Codex.Light.Model + " " + cfg.Agents.Codex.Light.Effort + "\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestAgentModel_EmptyModelPrintsNothing(t *testing.T) {
	t.Parallel()
	cfg := config.Default()
	cfg.Agents.Claude.Light.Model = ""
	if got := runAgentModelCmd(t, cfg, nil, t.TempDir(), "light"); got != "" {
		t.Errorf("got %q, want nothing", got)
	}
}

func TestAgentModel_CodexPrintsModelAndEffort(t *testing.T) {
	t.Parallel()
	cfg := config.Default()
	env := map[string]string{"GX_AGENT": "codex"}
	got := runAgentModelCmd(t, cfg, env, t.TempDir(), "worker")
	w := cfg.Agents.Codex
	if w.Effort == "" {
		t.Fatal("default codex worker has no effort")
	}
	if want := w.Model + " " + w.Effort + "\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	cfg.Agents.Codex.Effort = ""
	if got := runAgentModelCmd(t, cfg, env, t.TempDir(), "worker"); got != w.Model+"\n" {
		t.Errorf("empty effort: got %q, want the model alone", got)
	}

	cfg.Agents.Codex.Model = ""
	cfg.Agents.Codex.Effort = "high"
	if got := runAgentModelCmd(t, cfg, env, t.TempDir(), "worker"); got != "" {
		t.Errorf("empty model: got %q, want nothing", got)
	}
}

func TestAgentModel_ClaudePrintsModelOnlyEvenWithEffort(t *testing.T) {
	t.Parallel()
	cfg := config.Default()
	cfg.Agents.Claude.Effort = "high"
	if got := runAgentModelCmd(t, cfg, nil, t.TempDir(), "worker"); got != "sonnet\n" {
		t.Errorf("got %q, want the model alone", got)
	}
}

func TestAgentModel_ProjectOverlayApplies(t *testing.T) {
	t.Parallel()
	repo := testutil.TempRepo(t)
	store := t.TempDir()
	projectDir := filepath.Join(store, "proj")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pj := `{"name": "proj", "repo": "` + repo + `", "agents": {"claude": {"light": {"model": "project-light"}}}}`
	if err := os.WriteFile(filepath.Join(projectDir, "project.json"), []byte(pj), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	cfg.TicketStore.Path = store

	if got := runAgentModelCmd(t, cfg, nil, repo, "light"); got != "project-light\n" {
		t.Errorf("light = %q, want the project's override", got)
	}
	if got := runAgentModelCmd(t, cfg, nil, repo, "worker"); got != "sonnet\n" {
		t.Errorf("worker = %q, want the global value", got)
	}
}

func TestAgentModel_UnknownTierFails(t *testing.T) {
	t.Parallel()
	var stdout bytes.Buffer
	d := agentTestDeps(&stdout, nil)
	d.LoadConfig = func() (config.Config, error) { return config.Default(), nil }
	if err := execute(t, []string{"agent", "model", "huge"}, d); err == nil {
		t.Error("want an error for an unknown tier")
	}
}
