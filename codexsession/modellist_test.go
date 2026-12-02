package codexsession

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMultiAgentV1(t *testing.T) {
	t.Parallel()
	list := `{"fetched_at":"2026-12-01T00:00:00Z","models":[{"slug":"old","multi_agent_version":"v1"},{"slug":"new","multi_agent_version":"v2"},{"slug":"plain"}]}`
	cases := []struct {
		name, file, model string
		want              bool
	}{
		{"v1", list, "old", true},
		{"v2", list, "new", false},
		{"no version", list, "plain", false},
		{"absent model", list, "other", false},
		{"empty model", `{"models":[{"slug":"","multi_agent_version":"v1"}]}`, "", false},
		{"missing file", "", "old", false},
		{"bad JSON", `{"models":[`, "old", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			if c.file != "" {
				if err := os.WriteFile(filepath.Join(home, "models_cache.json"), []byte(c.file), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if got := MultiAgentV1(home, c.model); got != c.want {
				t.Errorf("MultiAgentV1(%q) = %v, want %v", c.model, got, c.want)
			}
		})
	}
}
