package agent

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/sessionlookup"
)

func TestDefaultDeps_CodexRolloutFromAnotherFolder(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	path := filepath.Join(home, "sessions", "2026", "01", "01", "rollout-2026-01-01T00-00-00-thread-1.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	rollout := `{"timestamp":"2026-01-02T03:04:05Z","type":"session_meta","payload":{"id":"thread-1","cwd":"/first"}}` + "\n" +
		`{"timestamp":"2026-01-02T03:04:06Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"total_tokens":15},"last_token_usage":{"input_tokens":10}}}}` + "\n"
	if err := os.WriteFile(path, []byte(rollout), 0o644); err != nil {
		t.Fatal(err)
	}
	d := DefaultDeps(config.Dirs{}, sessionlookup.Roots{CodexHome: home})

	if ok, err := d.VerifyCodexSession("/moved", "thread-1"); err != nil || !ok {
		t.Errorf("VerifyCodexSession = %v, %v; want true", ok, err)
	}
	if got, ok, err := d.ReadCodexContext("/moved", "thread-1"); err != nil || !ok || got != 10 {
		t.Errorf("ReadCodexContext = %d, %v, %v; want 10", got, ok, err)
	}
	if got, ok, err := d.ReadFirstContext("codex", "/moved", "thread-1"); err != nil || !ok || got != 10 {
		t.Errorf("ReadFirstContext = %d, %v, %v; want 10", got, ok, err)
	}
}
