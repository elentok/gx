package fixturectl

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/output"
)

func TestTurnAgent_RefusesAnIdleAgent(t *testing.T) {
	agentReadyTimeout = 200 * time.Millisecond
	t.Cleanup(func() { agentReadyTimeout = 10 * time.Second })

	const ticket = "demo:login-epic/01"
	home := t.TempDir()
	info := output.Output{StateDir: t.TempDir(), Env: []string{"HOME=" + home}}
	metaDir := filepath.Join(nativerunner.AgentsRoot(info.StateDir, "demo"), runs.IterationLabel(ticket))
	if err := os.MkdirAll(metaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	meta, err := json.Marshal(nativerunner.Meta{SessionID: "sess"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(metaDir, nativerunner.MetaFile), meta, 0o644); err != nil {
		t.Fatal(err)
	}
	marker := agentfake.LoginTicketPath(home, "sess")
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	err = turnAgent(info, ticket)
	if err == nil || !strings.Contains(err.Error(), "not in a turn") {
		t.Errorf("turn on an idle agent = %v, want a refusal", err)
	}
}
