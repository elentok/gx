package rigs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/server/servertest"
)

// OrphanMergeLock leaves the lock a merge of epic's ticket 01 that died
// mid-flight would: a dead owner, no marker. It returns the lock's directory.
func OrphanMergeLock(t *testing.T, h *servertest.Harness, epic string) string {
	t.Helper()
	// The lock root is the server's config's, not the process's.
	stateDir := filepath.Join(h.Env("XDG_STATE_HOME"), "gx")
	dir, err := rlmerge.MergeLockDirIn(stateDir, filepath.Join(h.TicketStore, "proj", epic))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	owner, _ := json.Marshal(rlmerge.MergeLockOwner{PID: servertest.DeadPID, Time: time.Now().UTC(), Epic: epic, Ticket: "01"})
	if err := os.WriteFile(filepath.Join(dir, "land.lock"), owner, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}
