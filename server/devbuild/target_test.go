package devbuild_test

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime/pprof"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/devvite/vitetest"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/ops"
)

func restartsAt(path string) func(*server.Config) {
	return func(c *server.Config) { c.RestartBinary = func() string { return path } }
}

// startChecked runs a server whose target check runs goTool.
func startChecked(t *testing.T, goTool fakeGo, opts ...func(*server.Config)) *servertest.Harness {
	t.Helper()
	fake := newFakeMake(t, "exit 0")
	fake.goTool = goTool
	return startServer(t, fake, vitetest.WriteDevCheckout(t, true), opts...)
}

// assertOff checks that the read and a start both say Build is off for code, and
// returns the read.
func assertOff(t *testing.T, h *servertest.Harness, code string) ops.DevBuildStatus {
	t.Helper()
	st := readBuild(t, h)
	if st.OffCode != code || st.OffReason == "" {
		t.Errorf("read = %+v, want off %s with a reason", st, code)
	}
	if res := startBuild(t, h); !res.Refused || res.Reason != code || res.Message != st.OffReason {
		t.Errorf("start = %+v, want refused %s with %q", res, code, st.OffReason)
	}
	return st
}

func TestTarget_AnotherRestartBinaryIsAMismatch(t *testing.T) {
	t.Parallel()
	restart := filepath.Join(t.TempDir(), "gx")
	goTool := newFakeGo(t, printTarget(fakeTarget))
	h := startChecked(t, goTool, restartsAt(restart))

	st := assertOff(t, h, ops.ReasonDevBuildTargetMismatch)

	want := "Build is off. make install writes to " + fakeTarget + ", but a restart starts " + restart + "."
	if st.OffReason != want || st.InstallTarget != fakeTarget || st.RestartBinary != restart {
		t.Errorf("read = %+v, want %q and both paths", st, want)
	}
	if st.State != ops.DevBuildStateIdle {
		t.Errorf("state = %q, want idle after a refused start", st.State)
	}
}

func TestTarget_TheRestartBinaryAllowsAStart(t *testing.T) {
	t.Parallel()
	goTool := newFakeGo(t, printTarget(fakeTarget))
	h := startChecked(t, goTool)

	st := readBuild(t, h)
	if st.OffCode != "" || st.OffReason != "" || st.InstallTarget != fakeTarget || st.RestartBinary != fakeTarget {
		t.Errorf("read = %+v, want Build allowed", st)
	}
	if res := startBuild(t, h); res.Refused {
		t.Fatalf("start = %+v, want accepted", res)
	}
	awaitEnd(t, h)

	wantDir, err := filepath.EvalSymlinks(st.Checkout)
	if err != nil {
		t.Fatal(err)
	}
	if got := goTool.record(t, "arg"); got != "list -find -f {{.Target}} ." {
		t.Errorf("go arguments = %q", got)
	}
	if got := goTool.record(t, "cwd"); got != wantDir {
		t.Errorf("go folder = %q, want %q", got, wantDir)
	}
	if got := goTool.record(t, "env"); got != "from-server" {
		t.Errorf("go env value = %q, want from-server", got)
	}
}

func TestTarget_SymlinksAreResolved(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := func(name string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	link := func(name, to string) string {
		path := filepath.Join(dir, name)
		if err := os.Symlink(to, path); err != nil {
			t.Fatal(err)
		}
		return path
	}
	real, other := file("gx"), file("other")
	toReal, toDir := link("to-gx", real), link("to-dir", dir)

	for _, tc := range []struct {
		name, target, restart string
		match                 bool
	}{
		{"symlinked target", toReal, real, true},
		{"symlinked restart binary", real, toReal, true},
		{"missing target file", filepath.Join(toDir, "new"), filepath.Join(dir, "new"), true},
		{"missing folder", filepath.Join(toDir, "no", "gx"), filepath.Join(dir, "no", "gx"), true},
		{"two files", real, other, false},
		{"two missing files", filepath.Join(dir, "a"), filepath.Join(dir, "b"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := startChecked(t, newFakeGo(t, printTarget(tc.target)), restartsAt(tc.restart))

			st := readBuild(t, h)

			want := ""
			if !tc.match {
				want = ops.ReasonDevBuildTargetMismatch
			}
			if st.OffCode != want || st.InstallTarget != tc.target || st.RestartBinary != tc.restart {
				t.Errorf("read = %+v, want off code %q and the unresolved paths", st, want)
			}
		})
	}
}

// Large: a go child that outlives the check timeout and holds the pipes open hangs the target check, which needs a real process.
func TestTarget_Unknown(t *testing.T) {
	t.Parallel()
	const shortLimit = 100 * time.Millisecond
	noGo := func(c *server.Config) { c.Env = append(c.Env, "PATH="+t.TempDir()) }
	short := func(c *server.Config) { c.DevBuildTargetTimeout = shortLimit }
	for _, tc := range []struct {
		name, body, want string
		opts             []func(*server.Config)
	}{
		{name: "go missing", body: printTarget(fakeTarget), want: "go not found", opts: []func(*server.Config){noGo}},
		{name: "failing check", body: "echo 'go.mod is broken' >&2; exit 1", want: "go.mod is broken"},
		{name: "slow check", body: holdUntilReleased, want: "longer than", opts: []func(*server.Config){short}},
		// The child keeps the pipes open after go is gone.
		{name: "slow child", body: holdUntilReleased + " & wait", want: "longer than",
			opts: []func(*server.Config){short}},
		{name: "empty output", body: "exit 0", want: "no install target"},
		{name: "relative path", body: printTarget("bin/gx"), want: "bin/gx"},
		{name: "empty restart binary", body: printTarget(fakeTarget), want: "a restart starts",
			opts: []func(*server.Config){restartsAt("")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := startChecked(t, newFakeGo(t, tc.body), tc.opts...)

			st := assertOff(t, h, ops.ReasonDevBuildTargetUnknown)

			if !strings.Contains(st.OffReason, tc.want) {
				t.Errorf("reason = %q, want it to hold %q", st.OffReason, tc.want)
			}
			if tc.name != "empty restart binary" && !strings.HasPrefix(st.OffReason, "Build is off. gx cannot find where make install writes: ") {
				t.Errorf("reason = %q, want it to start with the unknown-target text", st.OffReason)
			}
		})
	}
}

func TestTarget_AResultStaysWhileBuildIsOff(t *testing.T) {
	t.Parallel()
	goTool := newFakeGo(t, `[ -e "$ctl/broken" ] && { echo 'no go.mod' >&2; exit 1; }; `+printTarget(fakeTarget))
	fake := newFakeMake(t, "echo compile error; exit 2")
	fake.goTool = goTool
	h := startServer(t, fake, vitetest.WriteDevCheckout(t, true))
	startBuild(t, h)
	failed := awaitEnd(t, h)

	if err := os.WriteFile(filepath.Join(goTool.ctl, "broken"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	st := assertOff(t, h, ops.ReasonDevBuildTargetUnknown)

	if st.State != ops.DevBuildStateFailed || st.BuildID != failed.BuildID || st.LogPath == "" || st.LogPath != failed.LogPath ||
		!reflect.DeepEqual(st.Output, []string{"compile error"}) {
		t.Errorf("read = %+v, want the failed result %+v kept", st, failed)
	}
}

// Not parallel: it counts the goroutines that wait on a shared check.
func TestTarget_ReadsShareOneCheck(t *testing.T) {
	const reads = 4
	goTool := newFakeGo(t, holdUntilReleased+"; "+printTarget(fakeTarget))
	h := startChecked(t, goTool)
	got := make(chan ops.DevBuildStatus, reads)
	for range reads {
		go func() {
			st, err := h.Client.Admin.DevBuild(t.Context())
			if err != nil {
				t.Error(err)
			}
			got <- st
		}()
	}
	// The first read runs the check; the others must have joined it before it
	// ends.
	servertest.WaitFor(t, waitLimit, "the other reads to join the check", func() bool {
		return waitingOnSharedCheck(t) == reads-1
	})

	goTool.release(t)
	for range reads {
		select {
		case st := <-got:
			if st.InstallTarget != fakeTarget {
				t.Errorf("read = %+v, want the shared target", st)
			}
		case <-time.After(waitLimit):
			t.Fatal("a read did not answer")
		}
	}
	if n := goTool.runs(t); n != 1 {
		t.Errorf("go ran %d times, want once", n)
	}
	readBuild(t, h)
	if n := goTool.runs(t); n != 2 {
		t.Errorf("go ran %d times after a later read, want 2: nothing is cached", n)
	}
}

func TestTarget_AServerStopCancelsACheckInFlight(t *testing.T) {
	t.Parallel()
	goTool := newFakeGo(t, `touch "$ctl/checking"; `+holdUntilReleased)
	// Far past waitLimit, so only a cancel can end the check in time.
	h := startChecked(t, goTool, func(c *server.Config) { c.DevBuildTargetTimeout = 10 * waitLimit })
	read := make(chan struct{})
	go func() {
		defer close(read)
		// The stop ends the check, so the read may answer or fail.
		_, _ = h.Client.Admin.DevBuild(t.Context())
	}()
	servertest.WaitFor(t, waitLimit, "the check to start", func() bool {
		_, err := os.Stat(filepath.Join(goTool.ctl, "checking"))
		return err == nil
	})

	stopped := make(chan error, 1)
	go func() { stopped <- h.Stop() }()

	select {
	case err := <-stopped:
		if err != nil {
			t.Fatalf("stop: %v", err)
		}
	case <-time.After(waitLimit):
		// Let the check end, so the cleanup's stop is not held too.
		goTool.release(t)
		t.Fatal("the stop waited for the target check")
	}
	<-read
}

// waitingOnSharedCheck counts the goroutines blocked on another's check.
func waitingOnSharedCheck(t *testing.T) int {
	t.Helper()
	var stacks strings.Builder
	if err := pprof.Lookup("goroutine").WriteTo(&stacks, 2); err != nil {
		t.Fatal(err)
	}
	n := 0
	for g := range strings.SplitSeq(stacks.String(), "\n\n") {
		if strings.Contains(g, "singleflight.(*Group).Do(") && strings.Contains(g, "sync.(*WaitGroup).Wait(") {
			n++
		}
	}
	return n
}

func TestTarget_ARunningBuildRunsNoCheck(t *testing.T) {
	t.Parallel()
	goTool := newFakeGo(t, printTarget(fakeTarget))
	fake := newFakeMake(t, holdUntilReleased)
	fake.goTool = goTool
	h := startServer(t, fake, vitetest.WriteDevCheckout(t, true))
	startBuild(t, h)
	atStart := goTool.runs(t)

	st := readBuild(t, h)

	if st.State != ops.DevBuildStateRunning || st.InstallTarget != fakeTarget || st.RestartBinary != fakeTarget || st.OffCode != "" {
		t.Errorf("running read = %+v, want the target found at start", st)
	}
	if n := goTool.runs(t); atStart != 1 || n != atStart {
		t.Errorf("go ran %d times at start and %d after the read, want 1 and 1", atStart, n)
	}
	fake.release(t)
	awaitEnd(t, h)
}
