package main

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/fixturectl"
)

func shrinkReady(t *testing.T, limit time.Duration) {
	t.Helper()
	oldLimit, oldStep := readyLimit, readyStep
	readyLimit, readyStep = limit, 5*time.Millisecond
	t.Cleanup(func() { readyLimit, readyStep = oldLimit, oldStep })
}

// shortSocket returns a socket path short enough for the unix path limit.
func shortSocket(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "wr")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, "s")
}

func TestWaitListening(t *testing.T) {
	t.Run("returns once something listens", func(t *testing.T) {
		shrinkReady(t, 5*time.Second)
		sock := shortSocket(t)
		ln, err := net.Listen("unix", sock)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = ln.Close() })
		if err := waitListening(context.Background(), sock, make(chan error), time.Now().Add(readyLimit)); err != nil {
			t.Fatalf("waitListening = %v, want nil", err)
		}
	})

	t.Run("server exit wins", func(t *testing.T) {
		shrinkReady(t, 5*time.Second)
		exited := make(chan error, 1)
		exited <- errors.New("boom")
		err := waitListening(context.Background(), shortSocket(t), exited, time.Now().Add(readyLimit))
		if err == nil || !strings.Contains(err.Error(), "boom") {
			t.Fatalf("waitListening = %v, want the exit error", err)
		}
	})

	t.Run("cancelled context", func(t *testing.T) {
		shrinkReady(t, 5*time.Second)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := waitListening(ctx, shortSocket(t), make(chan error), time.Now().Add(readyLimit)); !errors.Is(err, context.Canceled) {
			t.Fatalf("waitListening = %v, want context.Canceled", err)
		}
	})

	t.Run("fails after the limit", func(t *testing.T) {
		shrinkReady(t, 50*time.Millisecond)
		err := waitListening(context.Background(), shortSocket(t), make(chan error), time.Now().Add(readyLimit))
		if err == nil || !strings.Contains(err.Error(), "did not answer") {
			t.Fatalf("waitListening = %v, want a limit error", err)
		}
	})
}

func TestWaitListening_SharedDeadline(t *testing.T) {
	shrinkReady(t, 5*time.Second)
	start := time.Now()
	err := waitListening(context.Background(), shortSocket(t), make(chan error), time.Now().Add(-time.Second))
	if err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Fatalf("waitListening = %v, want a limit error", err)
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("waitListening took %s, want it to use the caller's passed deadline", took)
	}
}

func TestSleepOrDone(t *testing.T) {
	t.Run("nil after the step", func(t *testing.T) {
		if err := sleepOrDone(context.Background(), make(chan error), time.Millisecond); err != nil {
			t.Fatalf("sleepOrDone = %v, want nil", err)
		}
	})

	t.Run("exit error", func(t *testing.T) {
		exited := make(chan error, 1)
		exited <- errors.New("boom")
		err := sleepOrDone(context.Background(), exited, time.Minute)
		if err == nil || !strings.Contains(err.Error(), "boom") {
			t.Fatalf("sleepOrDone = %v, want the exit error", err)
		}
	})

	t.Run("cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := sleepOrDone(ctx, make(chan error), time.Minute); !errors.Is(err, context.Canceled) {
			t.Fatalf("sleepOrDone = %v, want context.Canceled", err)
		}
	})
}

// Large: which ending the process saw only shows on a real one that gets a real signal.
func TestShutdownPrintsTheStopReason(t *testing.T) {
	t.Parallel()
	r := start(t, "health")
	r.Stop(t)
	if got, want := r.Stderr(), "gxfixture: stopping: received SIGTERM\n"; !strings.Contains(got, want) {
		t.Errorf("stderr = %q, want a line %q", got, want)
	}
}

// Large: a stop request and a signal cancel the same context, told apart only by a real process.
func TestShutdownPrintsAStopRequest(t *testing.T) {
	t.Parallel()
	r := start(t, "health")
	if err := fixturectl.Stop(strconv.Itoa(r.PID)); err != nil {
		t.Fatal(err)
	}
	r.WaitExit(t)
	got := r.Stderr()
	if want := "gxfixture: stopping: stop request (gxfixture stop)\n"; !strings.Contains(got, want) {
		t.Errorf("stderr = %q, want a line %q", got, want)
	}
	if strings.Contains(got, "SIGTERM") {
		t.Errorf("stderr = %q, want no signal named for a stop request", got)
	}
}

func TestWaitForEnd_CleanServerExitNamesTheMissingRestart(t *testing.T) {
	t.Parallel()
	waitFor := func(exit error) string {
		exited := make(chan error, 1)
		exited <- exit
		f := &fixture{root: t.TempDir()}
		err := f.waitForEnd(context.Background(), scenario{}, exited)
		if err == nil {
			t.Fatalf("waitForEnd(%v) = nil, want an error", exit)
		}
		return err.Error()
	}
	clean := waitFor(nil)
	for _, want := range []string{"status 0", "Restart", "StartsUp: true", "ServerStops", "ServerControl"} {
		if !strings.Contains(clean, want) {
			t.Errorf("clean exit error = %q, want it to name %q", clean, want)
		}
	}
	crash := waitFor(errors.New("signal: killed"))
	if !strings.HasPrefix(crash, "server exited: signal: killed\n") || strings.Contains(crash, "Restart") {
		t.Errorf("crash error = %q, want the exit error alone", crash)
	}
}

// Large: holder and child processes leaking after a server stop only show on real OS processes.
func TestShutdownStopsHolderAndChild(t *testing.T) {
	t.Parallel()
	r := start(t, "health")
	meta, ok := readAnyMeta(nativerunner.AgentsRoot(r.StateDir, project), "*")
	if !ok {
		t.Fatal("fixture did not record its held agent")
	}
	owners := []struct {
		role string
		pid  int
	}{
		{"holder", meta.HolderPID},
		{"child", meta.PID},
	}
	// Also clean up on failure so this regression test cannot leak its agent.
	t.Cleanup(func() {
		for _, owner := range owners {
			_ = syscall.Kill(-owner.pid, syscall.SIGKILL)
		}
	})
	r.Stop(t)
	for _, owner := range owners {
		if !testutil.Poll(5*time.Second, 50*time.Millisecond, func() bool {
			return syscall.Kill(owner.pid, 0) == syscall.ESRCH
		}) {
			t.Errorf("fixture left %s pid %d running after shutdown", owner.role, owner.pid)
		}
	}
}
