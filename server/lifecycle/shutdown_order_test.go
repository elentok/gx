package lifecycle_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/lifecycle"
	"github.com/elentok/gx/server/servertest"
)

// The recorder is process-wide, so this test must not run in parallel.
func TestServe_StoppingMarkerLivesDuringShutdown(t *testing.T) {
	h := servertest.Start(t)
	marker := filepath.Join(h.StateDir, lifecycle.StoppingFileName)
	var mu sync.Mutex
	var seen []string
	server.SetShutdownRecorder(func(step string) {
		raw, err := os.ReadFile(marker)
		mu.Lock()
		defer mu.Unlock()
		if err != nil || string(raw) != fmt.Sprintf("%0*d", lifecycle.LockPidWidth, os.Getpid()) {
			seen = append(seen, step)
		}
	})
	t.Cleanup(func() { server.SetShutdownRecorder(nil) })
	if err := h.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) > 0 {
		t.Errorf("steps without the marker holding the pid: %v", seen)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Errorf("marker after Serve returned: stat err = %v", err)
	}
}

func TestServe_ShutdownOrder(t *testing.T) {
	h := servertest.Start(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	select {
	case <-h.Server.StartupDone():
	case <-ctx.Done():
		t.Fatal("startup did not finish")
	}

	var mu sync.Mutex
	var got []string
	server.SetShutdownRecorder(func(step string) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, step)
	})
	t.Cleanup(func() { server.SetShutdownRecorder(nil) })

	if err := h.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	want := []string{
		"dev-build-close", "stop-fresh", "limits-events-stop", "budget-events-stop", "session-watches-close",
		"wait-startup", "wait-fresh", "wait-claude-login", "wait-claim", "wait-prune", "wait-budget", "wait-tokens",
		"wait-gates", "wait-cpu", "wait-storm", "wait-disks", "wait-migration-failures", "wait-health",
		"wait-usage", "wait-limit-reads", "wait-sweep", "wait-models", "wait-progress", "wait-pr-watch", "wait-schedules", "wait-launches",
		"config-watch-wait", "stop-hard-grace", "merges-close-and-wait", "stop-commits",
		"chat-close", "lock-release",
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(got, want) {
		t.Fatalf("shutdown order = %v\nwant %v", got, want)
	}
}
