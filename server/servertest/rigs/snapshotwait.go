package rigs

import (
	"context"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
)

// WaitForSnapshot polls the snapshot until session id satisfies ok: a
// restarted server's events may fire before a new stream subscribes.
func WaitForSnapshot(ctx context.Context, t *testing.T, h *servertest.Harness, id string, ok func(wire.SessionInfo) bool) wire.SessionInfo {
	t.Helper()
	var last wire.SessionInfo
	for {
		if snap, err := h.Client.Snapshot(ctx); err == nil {
			for _, s := range snap.Sessions {
				if s.ID == id {
					if last = s; ok(s) {
						return s
					}
				}
			}
		}
		select {
		case <-ctx.Done():
			t.Fatalf("session %s never matched; last %+v", id, last)
		case <-time.After(20 * time.Millisecond):
		}
	}
}
