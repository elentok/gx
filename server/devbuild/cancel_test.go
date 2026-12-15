package devbuild_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/devbuild"
	"github.com/elentok/gx/server/devvite/vitetest"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

// testGrace is long enough for a status read while a stop is still going.
const testGrace = time.Second

// withChildren is a make body that starts a child that dies on SIGTERM and one
// that ignores it, reports both pids and its own, runs onTerm, and then says it
// is ready.
func withChildren(onTerm string) string {
	// The loops end with the test's temp folder, so a failed test leaves nothing.
	return `sh -c 'echo $$ > "$0/plain"; while [ -d "$0" ]; do sleep 0.05; done' "$ctl" &
sh -c 'trap "" TERM; echo $$ > "$0/stubborn"; while [ -d "$0" ]; do sleep 0.05; done' "$ctl" &
while [ ! -s "$ctl/plain" ] || [ ! -s "$ctl/stubborn" ]; do sleep 0.01; done
echo $$ > "$ctl/leader"
` + onTerm + `
echo building
touch "$ctl/ready"
` + holdUntilReleased
}

func (f fakeMake) awaitReady(t *testing.T) {
	t.Helper()
	testutil.WaitFor(t, waitLimit, "the fake make to be ready", func() bool {
		_, err := os.Stat(filepath.Join(f.ctl, "ready"))
		return err == nil
	})
}

// awaitGone waits for every process of withChildren to be gone.
func (f fakeMake) awaitGone(t *testing.T) {
	t.Helper()
	for _, name := range []string{"leader", "plain", "stubborn"} {
		pid, err := strconv.Atoi(f.record(t, name))
		if err != nil {
			t.Fatal(err)
		}
		testutil.WaitFor(t, waitLimit, name+" to be gone", func() bool {
			return syscall.Kill(pid, 0) == syscall.ESRCH
		})
	}
}

func cancelBuild(t *testing.T, b *devbuild.Builder) {
	t.Helper()
	if err := b.Cancel(); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
}

// Large: only real processes show that a cancel kills a make whose children ignore SIGTERM and that the state waits for the whole group.
func TestCancel_StopsTheWholeGroup(t *testing.T) {
	t.Parallel()
	for name, onTerm := range map[string]string{
		"make ignores SIGTERM":        `trap '' TERM`,
		"make exits at once":          "",
		"make exits 0 after a cancel": `trap 'exit 0' TERM`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fake := newFakeMake(t, withChildren(onTerm))
			seen := make(chan devbuild.State, 64)
			var b *devbuild.Builder
			b = devbuild.New(devbuild.Config{
				Env: fake.env(), RestartBinary: restartsTarget, Checkout: inDir(t.TempDir()), LogDir: t.TempDir(), KillGrace: testGrace,
				Observer: func() { seen <- b.Snapshot().State },
			})
			if err := b.Cancel(); !errors.Is(err, devbuild.ErrNoBuild) {
				t.Errorf("Cancel while idle = %v, want ErrNoBuild", err)
			}
			start(t, b)
			fake.awaitReady(t)

			cancelBuild(t, b)
			if got := b.Snapshot().State; got != devbuild.StateRunning {
				t.Errorf("state during the stop = %q, want running", got)
			}
			cancelBuild(t, b)
			var snap devbuild.Snapshot
			testutil.WaitFor(t, waitLimit, "the build to be cancelled", func() bool {
				snap = b.Snapshot()
				return snap.State != devbuild.StateRunning
			})

			if snap.State != devbuild.StateCancelled || snap.ExitCode != nil || snap.Reason != "" {
				t.Errorf("result = %+v, want cancelled with no exit code or reason", snap)
			}
			// The stubborn child lasts until the SIGKILL, so an earlier end
			// means the state did not wait for the group.
			if snap.Duration < testGrace || snap.EndedAgo == nil {
				t.Errorf("duration = %v, ended ago = %v, want at least the grace", snap.Duration, snap.EndedAgo)
			}
			if snap.LogPath == "" || len(snap.Output) == 0 || snap.Output[0] != "building" {
				t.Errorf("log %q, output %q, want both kept", snap.LogPath, snap.Output)
			}
			fake.awaitGone(t)
			testutil.WaitFor(t, waitLimit, "an observer call for the end", func() bool {
				return len(seen) > 0 && <-seen == devbuild.StateCancelled
			})
			if err := b.Cancel(); !errors.Is(err, devbuild.ErrNoBuild) {
				t.Errorf("Cancel after the end = %v, want ErrNoBuild", err)
			}

			fake.release(t)
			start(t, b)
			if next := awaitResult(t, b); next.State != devbuild.StateDone || next.ID == snap.ID {
				t.Errorf("next build = %+v, want a new done build", next)
			}
		})
	}
}

// Large: only a real make with children shows Close stopping the whole group and refusing later starts.
func TestClose_StopsTheRunningBuildAndRefusesStarts(t *testing.T) {
	t.Parallel()
	fake := newFakeMake(t, withChildren(""))
	b := devbuild.New(devbuild.Config{Env: fake.env(), RestartBinary: restartsTarget, Checkout: inDir(t.TempDir()), LogDir: t.TempDir(), KillGrace: testGrace})
	start(t, b)
	fake.awaitReady(t)

	b.Close()

	if got := b.Snapshot().State; got != devbuild.StateCancelled {
		t.Errorf("state after Close = %q, want cancelled", got)
	}
	fake.awaitGone(t)
	if err := b.Start(); !errors.Is(err, devbuild.ErrClosed) {
		t.Errorf("Start after Close = %v, want ErrClosed", err)
	}
}

// Large: only real leftover children of a make that already succeeded show Close waiting for their stop.
func TestClose_WaitsForAnEndedBuildsGroup(t *testing.T) {
	t.Parallel()
	// make succeeds and leaves its children behind.
	fake := newFakeMake(t, strings.TrimSuffix(withChildren(""), holdUntilReleased))
	b := devbuild.New(devbuild.Config{Env: fake.env(), RestartBinary: restartsTarget, Checkout: inDir(t.TempDir()), LogDir: t.TempDir(), KillGrace: testGrace})
	start(t, b)
	if snap := awaitResult(t, b); snap.State != devbuild.StateDone {
		t.Fatalf("result = %+v, want done", snap)
	}
	ended := time.Now()

	b.Close()

	// The stop began as the build ended; half the grace allows for a late read.
	if took := time.Since(ended); took < testGrace/2 {
		t.Errorf("Close returned %v after the end, want it to wait for the stop", took)
	}
	fake.awaitGone(t)
}

func cancelRoute(t *testing.T, h *servertest.Harness) ops.DevBuildCancelResult {
	t.Helper()
	res, err := h.Client.Admin.CancelDevBuild(context.Background())
	if err != nil {
		t.Fatalf("CancelDevBuild: %v", err)
	}
	return res
}

func withGrace(c *server.Config) { c.DevBuildKillGrace = testGrace }

// Large: a running build must keep its own result when the dev checkout is changed or removed by a config reload, which needs a real server and make.
func TestRoutes_CancelAfterTheCheckoutIsRemoved(t *testing.T) {
	t.Parallel()
	checkout := vitetest.WriteDevCheckout(t, true)
	cfg := filepath.Join(t.TempDir(), "config.json")
	fake := newFakeMake(t, withChildren(""))
	h := startServer(t, fake, checkout, servertest.WithConfigFile(cfg), withGrace)
	ctx, stop := context.WithTimeout(context.Background(), 2*waitLimit)
	defer stop()
	startBuild(t, h)
	fake.awaitReady(t)
	running := readBuild(t, h)
	setCheckout := func(dir string) {
		t.Helper()
		servertest.WriteConfig(t, cfg, h.TicketStore, map[string]any{"server": map[string]any{"web": map[string]any{"dev-dir": dir}}})
		servertest.Reload(t, h)
	}
	for _, dir := range []string{vitetest.WriteDevCheckout(t, true), ""} {
		setCheckout(dir)
		st := readBuild(t, h)
		if st.State != ops.DevBuildStateRunning || st.BuildID != running.BuildID || st.Checkout != checkout {
			t.Errorf("read with checkout %q = %+v, want the running build %+v", dir, st, running)
		}
	}
	if res := startBuild(t, h); !res.Refused || res.Reason != ops.ReasonDevBuildNoCheckout {
		t.Errorf("start without a checkout = %+v, want refused %s", res, ops.ReasonDevBuildNoCheckout)
	}
	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Dev.HasCheckout {
		t.Fatalf("the checkout is still set: %+v", snap.Dev)
	}
	evs, err := h.Client.Events(ctx, snap.Seq)
	if err != nil {
		t.Fatal(err)
	}

	if res := cancelRoute(t, h); res.Refused {
		t.Fatalf("cancel = %+v, want accepted", res)
	}

	servertest.WaitFor(t, waitLimit, "the build to stop", func() bool {
		servertest.WaitForEvent(ctx, t, evs, ops.EventDevBuildChanged, "")
		return readBuild(t, h).State != ops.DevBuildStateRunning
	})
	assertIdleFor(t, h, "")
	setCheckout(checkout)
	st := readBuild(t, h)
	if st.State != ops.DevBuildStateCancelled || st.BuildID != running.BuildID || st.Checkout != checkout ||
		st.LogPath == "" || st.ExitCode != nil || st.DurationMs == nil || st.EndedAgoMs == nil {
		t.Errorf("read = %+v, want the build's own result", st)
	}
	fake.awaitGone(t)
	if res := cancelRoute(t, h); !res.Refused || res.Reason != ops.ReasonDevBuildNone || res.Message == "" {
		t.Errorf("cancel after the end = %+v, want refused %s", res, ops.ReasonDevBuildNone)
	}
}

// Large: a server restart must wait out the grace and kill the make group, which needs a real server and real child processes.
func TestRoutes_ServerStopStopsTheBuild(t *testing.T) {
	t.Parallel()
	fake := newFakeMake(t, withChildren(""))
	h := startServer(t, fake, vitetest.WriteDevCheckout(t, true), withGrace)
	startBuild(t, h)
	fake.awaitReady(t)

	began := time.Now()
	h.Restart(t)

	if took := time.Since(began); took < testGrace {
		t.Errorf("restart took %v, want the stop to wait out the grace", took)
	}
	fake.awaitGone(t)
	if st := readBuild(t, h); st.State != ops.DevBuildStateIdle {
		t.Errorf("read after the restart = %+v, want idle", st)
	}
}
