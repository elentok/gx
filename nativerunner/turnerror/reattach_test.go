package turnerror_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/nativerunner/proctable"
)

type noProcs struct{}

func (noProcs) Lookup(int) (proctable.Process, bool, error) { return proctable.Process{}, false, nil }

// Here and not in nativerunner, whose tests are at their size limit.
func TestHeadlessKeepsTheTurnErrorOfAnAgentThatEndedWhileDown(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "epic-10")
	meta, err := json.Marshal(nativerunner.Meta{Runner: "headless", SessionID: "sid-1", Label: "epic-10"})
	if err != nil {
		t.Fatal(err)
	}
	out := `{"type":"assistant","uuid":"a1","message":{},"error":"authentication_error","api_error_status":401}
{"type":"result","uuid":"r1","subtype":"success","is_error":true}
`
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{nativerunner.MetaFile: meta, nativerunner.OutFile: []byte(out)} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	r := &nativerunner.Headless{Root: root, Procs: noProcs{}}
	if _, verdict, err := r.Reattach("epic-10"); err != nil || verdict != nativerunner.VerdictFinished {
		t.Fatalf("Reattach = %v, %v; want finished", verdict, err)
	}
	// The session the previous server saved for the run.
	saved := agentrunner.Session{Label: "epic-10", ID: "epic-10", SessionID: "sid-1"}

	e, ok, err := r.TurnError(saved)
	if err != nil || !ok || e.Key != "a1" || !e.LoginError() {
		t.Fatalf("TurnError = %+v, %v, %v; want the login error a1", e, ok, err)
	}

	saved.SessionID = "sid-of-another-launch"
	if _, _, err := r.TurnError(saved); !errors.Is(err, agentrunner.ErrNotFound) {
		t.Fatalf("TurnError of another launch = %v, want ErrNotFound", err)
	}
}
