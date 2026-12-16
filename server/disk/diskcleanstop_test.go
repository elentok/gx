package disk_test

import (
	"context"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/gocachegate"
	"github.com/elentok/gx/server"
)

// ctxRunner is a cleanup runner that runs until its context ends.
type ctxRunner struct {
	started   chan struct{}
	cancelled atomic.Bool
}

func newCtxRunner() *ctxRunner { return &ctxRunner{started: make(chan struct{}, 4)} }

func (c *ctxRunner) run(ctx context.Context, _ []string, _ string) ([]byte, error) {
	c.started <- struct{}{}
	<-ctx.Done()
	c.cancelled.Store(true)
	return []byte("killed"), ctx.Err()
}

// stopsQuickly stops the server and fails when the stop is stuck behind the clean.
func stopsQuickly(t *testing.T, r *cleanRig) {
	t.Helper()
	stopped := make(chan error, 1)
	go func() { stopped <- r.h.Stop() }()
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatalf("stop: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not stop while a clean was running")
	}
}

func (r *cleanRig) wantQuietEnd(t *testing.T) {
	t.Helper()
	logs, _ := os.ReadFile(server.LogPath(r.h.StateDir))
	if strings.Contains(string(logs), "disk cleanup command failed") {
		t.Errorf("shutdown logged a failed cleanup command: %s", logs)
	}
	if n := r.countBodies("Disk clean"); n != 0 {
		t.Errorf("clean notices = %d after shutdown, want none", n)
	}
}

func TestDiskClean_ShutdownCancelsTheRunningClean(t *testing.T) {
	t.Parallel()
	run := newCtxRunner()
	r := startCleanRig(t, map[string]string{"proj": ""}, 0, 10*gb, func(c *server.Config) {
		c.CleanupRunner = run.run
		c.CleanupTimeout = time.Hour
	})
	r.setFree(3 * gb)
	<-run.started

	stopsQuickly(t, r)

	if !run.cancelled.Load() {
		t.Error("the cleanup command's context was not cancelled")
	}
	r.wantQuietEnd(t)
}

func (r *cleanRig) wantNoCommandOrUngatedWarning(t *testing.T) {
	t.Helper()
	if got := r.clean.recorded(); len(got) != 0 {
		t.Errorf("cleanup ran during shutdown: %v", got)
	}
	logs, _ := os.ReadFile(server.LogPath(r.h.StateDir))
	if strings.Contains(string(logs), "runs ungated") {
		t.Errorf("shutdown logged the ungated warning: %s", logs)
	}
	r.wantQuietEnd(t)
}

func TestDiskClean_ShutdownDuringTheCheckLockWaitEndsQuietly(t *testing.T) {
	t.Parallel()
	r := startCleanRig(t, map[string]string{"proj": ""}, 0, 10*gb)
	holdCheckLock(t, r.h.StateDir)
	r.setFree(3 * gb)
	r.letWatcherRead(t)

	stopsQuickly(t, r)

	r.wantNoCommandOrUngatedWarning(t)
}

func TestDiskClean_ShutdownDuringTheGateWaitEndsQuietly(t *testing.T) {
	t.Parallel()
	r := startCleanRig(t, map[string]string{"proj": ""}, 0, 10*gb)
	release := gocachegate.Register(r.h.StateDir)
	defer release()
	r.setFree(3 * gb)
	r.letWatcherRead(t)

	stopsQuickly(t, r)

	r.wantNoCommandOrUngatedWarning(t)
}

func TestDiskCleanNow_ShutdownCancelsTheClean(t *testing.T) {
	t.Parallel()
	run := newCtxRunner()
	r := startCleanRig(t, map[string]string{"proj": ""}, 0, 0, func(c *server.Config) {
		c.CleanupRunner = run.run
		c.CleanupTimeout = time.Hour
	})
	r.known(t)
	done := r.cleanNowAsync()
	<-run.started

	stopsQuickly(t, r)

	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the clean now request did not return")
	}
	if !run.cancelled.Load() {
		t.Error("the cleanup command's context was not cancelled")
	}
	r.wantQuietEnd(t)
}
