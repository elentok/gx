package main

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/fixturectl"
)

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
