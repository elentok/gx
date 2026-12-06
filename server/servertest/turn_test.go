package servertest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/testutil/agentfake"
)

// The runner reads working while claude starts. WaitWorking must not take that
// reading for the turn: only the fake's busy status file says the turn began.
func TestWaitWorking_StartupReadingIsNotATurn(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	h := &ptyHooks{tb: t, env: []string{"CLAUDE_CONFIG_DIR=" + dir}}
	turn := &Turn{h: h, sessionID: "sess-1", status: func() (agentrunner.Status, error) {
		return agentrunner.Status{State: agentrunner.StateWorking}, nil
	}}
	writePid := func(status string) {
		t.Helper()
		body, err := json.Marshal(agentfake.PidFile{SessionID: "sess-1", Status: status})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(dir, "sessions"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "sessions", "1.json"), body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writePid(agentfake.StatusIdle)

	done := make(chan error, 1)
	go func() { done <- turn.WaitWorking() }()
	select {
	case err := <-done:
		t.Fatalf("WaitWorking returned %v while the fake was idle", err)
	case <-time.After(300 * time.Millisecond): // negative wait: a return would come at the first poll
	}

	writePid(agentfake.StatusBusy)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("WaitWorking after the fake turned busy = %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("WaitWorking did not return once the fake turned busy")
	}
}
