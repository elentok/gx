package metrics

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSessionSpan(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	homes := SessionHomes{Claude: home, Codex: filepath.Join(home, ".codex")}
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(home, ".claude/projects/p/claude-1.jsonl"),
		`{"type":"user","timestamp":"2026-01-01T10:00:00Z"}`+"\n"+
			`{"type":"user","timestamp":"2026-01-01T10:30:00Z"}`+"\n")
	write(filepath.Join(homes.Codex, "sessions/rollout-codex-1.jsonl"),
		`{"timestamp":"2026-01-01T11:00:00Z","type":"session_meta","payload":{"id":"codex-1","cwd":"/gone"}}`+"\n"+
			`{"timestamp":"2026-01-01T11:45:00Z","type":"event_msg","payload":{"type":"agent_message"}}`+"\n")

	for id, want := range map[string][2]string{
		"claude-1": {"2026-01-01T10:00:00Z", "2026-01-01T10:30:00Z"},
		"codex-1":  {"2026-01-01T11:00:00Z", "2026-01-01T11:45:00Z"},
	} {
		start, end, ok := SessionSpan(homes, id)
		if !ok || start.Format(time.RFC3339) != want[0] || end.Format(time.RFC3339) != want[1] {
			t.Errorf("SessionSpan(%s) = %v, %v, %v; want %v", id, start, end, ok, want)
		}
	}
	if _, _, ok := SessionSpan(homes, "unknown"); ok {
		t.Error("an unknown id was found")
	}
}
