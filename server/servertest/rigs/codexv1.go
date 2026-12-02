package rigs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// MarkCodexV1 writes the model list of the Codex home with models marked v1.
func MarkCodexV1(t *testing.T, home string, models ...string) {
	t.Helper()
	entries := make([]string, len(models))
	for i, m := range models {
		entries[i] = fmt.Sprintf(`{"slug":%q,"multi_agent_version":"v1"}`, m)
	}
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	list := `{"models":[` + strings.Join(entries, ",") + `]}`
	if err := os.WriteFile(filepath.Join(home, "models_cache.json"), []byte(list), 0o644); err != nil {
		t.Fatal(err)
	}
}
