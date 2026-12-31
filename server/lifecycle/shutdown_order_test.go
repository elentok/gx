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
	"github.com/elentok/gx/server/wire/ops"
)

func TestServe_ShutdownReleasesHeldAsks(t *testing.T) {
	h := servertest.Start(t)
	// Bounds the test: a shutdown that waits on the hold ends here, with an error.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req := ops.AskHookRequest{Session: "s1", ToolUseID: "t1"}
	registered := make(chan struct{})
	var res ops.AskHookResult
	var askErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		res, askErr = h.Client.Sessions.AskHold(ctx, req, func() { close(registered) })
	}()
	select {
	case <-registered:
	case <-done:
		t.Fatalf("ask returned before it was held: %+v, %v", res, askErr)
	}

	if err := h.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	<-done
	if askErr != nil || res.Decision != ops.AskHookRelease {
		t.Errorf("held ask = %+v, %v, want a release", res, askErr)
	}
	req.ToolUseID = "t2"
	if got := h.Server.Sessions().HoldAsk(ctx, req); got.Decision != ops.AskHookRelease || ctx.Err() != nil {
		t.Errorf("later ask = %+v, ctx err %v, want a release at once", got, ctx.Err())
	}
}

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
		"wait-small-tasks", "wait-cost-jumps", "wait-gates", "wait-cpu", "wait-storm", "wait-disks", "wait-migration-failures", "wait-health",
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
