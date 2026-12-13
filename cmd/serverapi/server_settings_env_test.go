package serverapi

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/servertest"
)

func TestServerSettings_PrintsSkipReasonsAndStartsOnBadEntry(t *testing.T) {
	store := t.TempDir()
	path := filepath.Join(t.TempDir(), "config.json")
	servertest.WriteConfig(t, path, store, map[string]any{
		"agents": map[string]any{"env": []string{"HOME=/tmp", "OK=1"}},
	})
	h := servertest.StartWithStore(t, store, servertest.WithConfigFile(path))
	var out bytes.Buffer
	if err := runServerSettings(context.Background(), h.Client, &out, "global", false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `skipped "HOME=/tmp": `) || strings.Contains(out.String(), `skipped "OK=1"`) {
		t.Errorf("output:\n%s", out.String())
	}
}
