package projects

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/elentok/gx/server/settings"
)

// A probe reads the agent variables quietly; only a real launch logs a
// skipped entry, once.
func TestLaunchVariables_LogsOnlyFromLaunchForm(t *testing.T) {
	t.Parallel()
	reg, _, _ := projectFileFixture(t)
	var buf bytes.Buffer
	reg.log = slog.New(slog.NewTextHandler(&buf, nil))
	reg.settings.Store(&settings.Settings{AgentsEnv: []string{"no-equals-sign"}})

	reg.LaunchVariables("proj")
	reg.LaunchEnv("proj")
	if buf.Len() != 0 {
		t.Fatalf("probe logged: %s", buf.String())
	}
	reg.LaunchVariablesLogged("proj")
	if n := strings.Count(buf.String(), "agent env entry skipped"); n != 1 {
		t.Fatalf("launch logged %d lines, want 1: %s", n, buf.String())
	}
}
