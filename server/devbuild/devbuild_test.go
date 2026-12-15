package devbuild_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/server/devbuild"
	"github.com/elentok/gx/testutil"
)

const waitLimit = 5 * time.Second

// fakeMake is a shell script named `make`. Each run records its argument, its
// folder and $GX_FAKE_VALUE, then runs the test's body.
type fakeMake struct {
	bin string
	// ctl holds the records; the body sees it as $ctl.
	ctl string
	// goTool answers the target check. It has its own folder, so a test can
	// leave make off the PATH and keep it.
	goTool fakeGo
}

// fakeTarget is the install target the default fake `go` prints and
// restartsTarget names, so Build is allowed. No file is there.
const fakeTarget = "/gx-test-no-such-folder/bin/gx"

func restartsTarget() string { return fakeTarget }

// fakeGo is a shell script named `go`. Each run is counted and records its
// arguments, its folder and $GX_FAKE_VALUE, then runs the test's body.
type fakeGo struct{ fakeTool }

// fakeTool is a fake program's folder and records.
type fakeTool struct{ bin, ctl string }

func printTarget(path string) string { return "echo '" + path + "'" }

func newFakeGo(t *testing.T, body string) fakeGo {
	t.Helper()
	f := fakeGo{fakeTool{bin: t.TempDir(), ctl: t.TempDir()}}
	script := "#!/bin/sh\n" +
		"ctl='" + f.ctl + "'\n" +
		// The records' tools, also when the test narrows the PATH.
		"PATH=$PATH:/usr/bin:/bin\n" +
		`echo run >> "$ctl/runs"` + "\n" +
		`echo "$*" > "$ctl/arg"` + "\n" +
		`pwd -P > "$ctl/cwd"` + "\n" +
		`echo "$GX_FAKE_VALUE" > "$ctl/env"` + "\n" +
		body + "\n"
	if err := os.WriteFile(filepath.Join(f.bin, "go"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f fakeGo) runs(t *testing.T) int {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f.ctl, "runs"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return strings.Count(string(b), "run")
}

// holdUntilReleased is a body line that waits for fakeMake.release. It also
// ends once the test's temp folder is gone, so a failed test leaves no process.
const holdUntilReleased = `while [ -d "$ctl" ] && [ ! -e "$ctl/release" ]; do sleep 0.01; done`

func newFakeMake(t *testing.T, body string) fakeMake {
	t.Helper()
	f := fakeMake{bin: t.TempDir(), ctl: t.TempDir(), goTool: newFakeGo(t, printTarget(fakeTarget))}
	script := "#!/bin/sh\n" +
		"ctl='" + f.ctl + "'\n" +
		`echo "$1" > "$ctl/arg"` + "\n" +
		`pwd -P > "$ctl/cwd"` + "\n" +
		`echo "$GX_FAKE_VALUE" > "$ctl/env"` + "\n" +
		body + "\n"
	if err := os.WriteFile(filepath.Join(f.bin, "make"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return f
}

// env puts the fakes ahead of the system folders, which their bodies need.
func (f fakeMake) env() []string {
	return []string{"PATH=" + f.bin + ":" + f.goTool.bin + ":/usr/bin:/bin", "GX_FAKE_VALUE=from-config"}
}

func (f fakeMake) release(t *testing.T) {
	t.Helper()
	fakeTool{f.bin, f.ctl}.release(t)
}

func (f fakeMake) record(t *testing.T, name string) string {
	t.Helper()
	return fakeTool{f.bin, f.ctl}.record(t, name)
}

func (f fakeTool) release(t *testing.T) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.ctl, "release"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f fakeTool) record(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(f.ctl, name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

func inDir(dir string) func() string { return func() string { return dir } }

// awaitResult waits for the running build to end.
func awaitResult(t *testing.T, b *devbuild.Builder) devbuild.Snapshot {
	t.Helper()
	var snap devbuild.Snapshot
	testutil.WaitFor(t, waitLimit, "the build to end", func() bool {
		snap = b.Snapshot()
		return snap.State == devbuild.StateDone || snap.State == devbuild.StateFailed
	})
	return snap
}

func start(t *testing.T, b *devbuild.Builder) {
	t.Helper()
	if err := b.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
}

func TestStart_RunsMakeInstallInTheCheckout(t *testing.T) {
	t.Parallel()
	checkout := t.TempDir()
	fake := newFakeMake(t, "exit 0")
	b := devbuild.New(devbuild.Config{Env: fake.env(), RestartBinary: restartsTarget, Checkout: inDir(checkout), LogDir: t.TempDir()})

	start(t, b)
	snap := awaitResult(t, b)

	if snap.State != devbuild.StateDone || snap.ExitCode == nil || *snap.ExitCode != 0 || snap.Reason != "" {
		t.Errorf("snapshot = %+v, want done with exit code 0", snap)
	}
	if got := fake.record(t, "arg"); got != "install" {
		t.Errorf("argument = %q, want install", got)
	}
	want, err := filepath.EvalSymlinks(checkout)
	if err != nil {
		t.Fatal(err)
	}
	if got := fake.record(t, "cwd"); got != want {
		t.Errorf("folder = %q, want %q", got, want)
	}
	if got := fake.record(t, "env"); got != "from-config" {
		t.Errorf("env value = %q, want from-config", got)
	}
}

func TestStart_FailedBuilds(t *testing.T) {
	t.Parallel()
	exitCode := func(n int) *int { return &n }
	tests := []struct {
		name string
		// body is the fake make; empty means no make on PATH.
		body       string
		wantCode   *int
		wantReason string // a substring; empty means no reason
	}{
		{name: "missing pnpm", body: "echo 'pnpm: command not found' >&2; exit 2", wantCode: exitCode(2)},
		{name: "no make", wantReason: "make not found"},
		{name: "killed by a signal", body: "kill -KILL $$", wantReason: "killed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			// Without a body the PATH holds the fake go only.
			env := []string{"PATH=" + newFakeGo(t, printTarget(fakeTarget)).bin}
			if tt.body != "" {
				env = newFakeMake(t, tt.body).env()
			}
			seen := make(chan devbuild.State, 8)
			var b *devbuild.Builder
			b = devbuild.New(devbuild.Config{
				Env:           env,
				RestartBinary: restartsTarget,
				Checkout:      inDir(t.TempDir()),
				LogDir:        t.TempDir(),
				Observer:      func() { seen <- b.Snapshot().State },
			})

			start(t, b)
			snap := awaitResult(t, b)

			if snap.State != devbuild.StateFailed {
				t.Errorf("state = %q, want failed", snap.State)
			}
			switch {
			case tt.wantCode == nil && snap.ExitCode != nil:
				t.Errorf("exit code = %d, want none", *snap.ExitCode)
			case tt.wantCode != nil && (snap.ExitCode == nil || *snap.ExitCode != *tt.wantCode):
				t.Errorf("exit code = %v, want %d", snap.ExitCode, *tt.wantCode)
			}
			if tt.wantReason == "" && snap.Reason != "" || !strings.Contains(snap.Reason, tt.wantReason) {
				t.Errorf("reason = %q, want %q", snap.Reason, tt.wantReason)
			}
			if tt.name == "no make" && snap.Reason != tt.wantReason {
				t.Errorf("reason = %q, want exactly %q", snap.Reason, tt.wantReason)
			}
			// Output adds calls between the start's and the end's.
			var got []devbuild.State
			for len(got) == 0 || got[len(got)-1] == devbuild.StateRunning {
				select {
				case state := <-seen:
					got = append(got, state)
				case <-time.After(waitLimit):
					t.Fatalf("observer read %q, then no call for the end", got)
				}
			}
			if len(got) < 2 || got[len(got)-1] != devbuild.StateFailed {
				t.Errorf("observer read %q, want running, then failed", got)
			}
		})
	}
}

func TestStart_Refusals(t *testing.T) {
	t.Parallel()
	t.Run("no checkout", func(t *testing.T) {
		t.Parallel()
		b := devbuild.New(devbuild.Config{Env: []string{}, Checkout: inDir("")})

		if err := b.Start(); !errors.Is(err, devbuild.ErrNoCheckout) {
			t.Errorf("Start = %v, want ErrNoCheckout", err)
		}
		if got := b.Snapshot().State; got != devbuild.StateIdle {
			t.Errorf("state = %q, want idle", got)
		}
	})
	t.Run("already running", func(t *testing.T) {
		t.Parallel()
		fake := newFakeMake(t, holdUntilReleased)
		b := devbuild.New(devbuild.Config{Env: fake.env(), RestartBinary: restartsTarget, Checkout: inDir(t.TempDir()), LogDir: t.TempDir()})
		start(t, b)
		defer awaitResult(t, b)
		defer fake.release(t)
		id := b.Snapshot().ID

		if err := b.Start(); !errors.Is(err, devbuild.ErrRunning) {
			t.Errorf("second Start = %v, want ErrRunning", err)
		}
		if got := b.Snapshot().ID; got != id {
			t.Errorf("a refused start changed the build id from %q to %q", id, got)
		}
	})
}

func TestSnapshot_FollowsTwoBuilds(t *testing.T) {
	t.Parallel()
	first, second := t.TempDir(), t.TempDir()
	var checkout atomic.Value
	checkout.Store(first)
	fake := newFakeMake(t, holdUntilReleased)
	seen := make(chan devbuild.State, 8)
	var b *devbuild.Builder
	b = devbuild.New(devbuild.Config{
		Env:           fake.env(),
		RestartBinary: restartsTarget,
		Checkout:      func() string { return checkout.Load().(string) },
		LogDir:        t.TempDir(),
		Observer:      func() { seen <- b.Snapshot().State },
	})
	observed := func(want devbuild.State) {
		t.Helper()
		select {
		case got := <-seen:
			if got != want {
				t.Errorf("observer read %q, want %q", got, want)
			}
		case <-time.After(waitLimit):
			t.Fatalf("observer was not called for %q", want)
		}
	}

	idle := b.Snapshot()
	want := devbuild.Snapshot{State: devbuild.StateIdle, Checkout: first}
	if !reflect.DeepEqual(idle, want) {
		t.Errorf("new module = %+v, want %+v", idle, want)
	}

	start(t, b) // returns while make holds
	observed(devbuild.StateRunning)
	checkout.Store(second)
	running := b.Snapshot()
	if running.State != devbuild.StateRunning || running.Checkout != first || running.ID == "" {
		t.Errorf("running = %+v, want running in %q with an id", running, first)
	}
	if running.EndedAgo != nil || running.ExitCode != nil {
		t.Errorf("running = %+v, want no end time and no exit code", running)
	}
	testutil.WaitFor(t, waitLimit, "the elapsed time to grow", func() bool {
		return b.Snapshot().Duration > running.Duration
	})

	// A result shows only under its own checkout.
	checkout.Store(first)
	fake.release(t)
	observed(devbuild.StateDone)
	done := b.Snapshot()
	if done.State != devbuild.StateDone || done.Checkout != first || done.ID != running.ID {
		t.Errorf("done = %+v, want build %q done in %q", done, running.ID, first)
	}
	if done.EndedAgo == nil {
		t.Fatal("the first read after the end has no time since the end")
	}
	var later devbuild.Snapshot
	testutil.WaitFor(t, waitLimit, "the time since the end to grow", func() bool {
		later = b.Snapshot()
		return later.EndedAgo != nil && *later.EndedAgo > *done.EndedAgo
	})
	if later.Duration != done.Duration || done.Duration <= running.Duration {
		t.Errorf("final time = %v then %v after running %v, want one frozen larger value",
			done.Duration, later.Duration, running.Duration)
	}

	checkout.Store(second)
	start(t, b)
	if next := awaitResult(t, b); next.ID == done.ID || next.Checkout != second {
		t.Errorf("second build = %+v, want a new id in %q", next, second)
	}
}

// Large: only a real child that ignores SIGTERM shows the result not waiting for the group stop while the child still dies after the grace.
func TestStart_StopsTheGroupAfterMakeExits(t *testing.T) {
	t.Parallel()
	// The trap is set before the fork, so the child ignores SIGTERM from birth.
	fake := newFakeMake(t, `trap '' TERM; sleep 60 & echo $! > "$ctl/child"`)
	b := devbuild.New(devbuild.Config{
		Env:           fake.env(),
		RestartBinary: restartsTarget,
		Checkout:      inDir(t.TempDir()),
		LogDir:        t.TempDir(),
		KillGrace:     500 * time.Millisecond,
	})

	start(t, b)
	snap := awaitResult(t, b)
	pid, err := strconv.Atoi(fake.record(t, "child"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })

	if snap.State != devbuild.StateDone {
		t.Errorf("state = %q, want done", snap.State)
	}
	if err := syscall.Kill(pid, 0); err != nil {
		t.Fatalf("child gone before the grace passed (%v): the result waited for the group stop", err)
	}
	testutil.WaitFor(t, waitLimit, "the child to be killed", func() bool {
		return syscall.Kill(pid, 0) == syscall.ESRCH
	})
}
