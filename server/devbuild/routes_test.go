package devbuild_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/devvite/vitetest"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

// startServer runs a test server with buildOptions.
func startServer(t *testing.T, fake fakeMake, checkout string, opts ...func(*server.Config)) *servertest.Harness {
	t.Helper()
	return servertest.Start(t, append(buildOptions(fake, checkout), opts...)...)
}

// buildOptions make checkout the Dev checkout, put the fakes first on the
// server's PATH and name the fake target as the restart binary.
func buildOptions(fake fakeMake, checkout string) []func(*server.Config) {
	return []func(*server.Config){
		servertest.WithEnv("PATH="+fake.bin+":"+fake.goTool.bin+":"+os.Getenv("PATH"), "GX_FAKE_VALUE=from-server"),
		func(c *server.Config) {
			c.Settings.WebDevDir = checkout
			c.RestartBinary = restartsTarget
		},
	}
}

func startBuild(t *testing.T, h *servertest.Harness) ops.DevBuildStartResult {
	t.Helper()
	res, err := h.Client.Admin.StartDevBuild(context.Background())
	if err != nil {
		t.Fatalf("StartDevBuild: %v", err)
	}
	return res
}

func readBuild(t *testing.T, h *servertest.Harness) ops.DevBuildStatus {
	t.Helper()
	st, err := h.Client.Admin.DevBuild(context.Background())
	if err != nil {
		t.Fatalf("DevBuild: %v", err)
	}
	return st
}

func awaitEnd(t *testing.T, h *servertest.Harness) ops.DevBuildStatus {
	t.Helper()
	var st ops.DevBuildStatus
	servertest.WaitFor(t, waitLimit, "the build to end", func() bool {
		st = readBuild(t, h)
		return st.State == ops.DevBuildStateDone || st.State == ops.DevBuildStateFailed
	})
	return st
}

func TestRoutes_ReadFollowsABuild(t *testing.T) {
	t.Parallel()
	checkout := vitetest.WriteDevCheckout(t, true)
	fake := newFakeMake(t, holdUntilReleased)
	h := startServer(t, fake, checkout)
	ctx, cancel := context.WithTimeout(context.Background(), 2*waitLimit)
	defer cancel()
	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	evs, err := h.Client.Events(ctx, snap.Seq)
	if err != nil {
		t.Fatal(err)
	}

	idle := readBuild(t, h)
	want := ops.DevBuildStatus{State: ops.DevBuildStateIdle, Checkout: checkout, InstallTarget: fakeTarget, RestartBinary: fakeTarget}
	if !reflect.DeepEqual(idle, want) {
		t.Errorf("idle read = %+v, want %+v", idle, want)
	}

	if res := startBuild(t, h); res.Refused {
		t.Fatalf("start = %+v, want accepted", res)
	}
	servertest.WaitForEvent(ctx, t, evs, ops.EventDevBuildChanged, "")
	running := readBuild(t, h)
	if running.State != ops.DevBuildStateRunning || running.BuildID == "" || running.Checkout != checkout ||
		running.DurationMs == nil || running.EndedAgoMs != nil || running.ExitCode != nil || running.Reason != "" {
		t.Errorf("running read = %+v", running)
	}

	second := startBuild(t, h)
	if !second.Refused || second.Reason != ops.ReasonDevBuildRunning || second.Message == "" {
		t.Errorf("second start = %+v, want refused %s", second, ops.ReasonDevBuildRunning)
	}

	fake.release(t)
	done := awaitEnd(t, h)
	servertest.WaitForEvent(ctx, t, evs, ops.EventDevBuildChanged, "")
	if done.State != ops.DevBuildStateDone || done.BuildID != running.BuildID || done.Checkout != checkout ||
		done.DurationMs == nil || done.EndedAgoMs == nil || done.ExitCode == nil || *done.ExitCode != 0 || done.Reason != "" {
		t.Fatalf("done read = %+v", done)
	}
	servertest.WaitFor(t, waitLimit, "ended_ago_ms to grow", func() bool {
		later := readBuild(t, h)
		if *later.DurationMs != *done.DurationMs {
			t.Fatalf("final time moved: %d, then %d", *done.DurationMs, *later.DurationMs)
		}
		return *later.EndedAgoMs > *done.EndedAgoMs
	})

	if got := fake.record(t, "arg"); got != "install" {
		t.Errorf("argument = %q, want install", got)
	}
	wantDir, err := filepath.EvalSymlinks(checkout)
	if err != nil {
		t.Fatal(err)
	}
	if got := fake.record(t, "cwd"); got != wantDir {
		t.Errorf("folder = %q, want %q", got, wantDir)
	}
	if got := fake.record(t, "env"); got != "from-server" {
		t.Errorf("env value = %q, want from-server", got)
	}
}

func TestRoutes_StateOnlyReadRunsNoGo(t *testing.T) {
	t.Parallel()
	fake := newFakeMake(t, holdUntilReleased)
	h := startServer(t, fake, vitetest.WriteDevCheckout(t, true))
	readState := func() ops.DevBuildState {
		t.Helper()
		state, err := h.Client.Admin.DevBuildState(context.Background())
		if err != nil {
			t.Fatalf("DevBuildState: %v", err)
		}
		return state
	}

	if state := readState(); state != ops.DevBuildStateIdle {
		t.Errorf("state = %q, want idle", state)
	}
	if n := fake.goTool.runs(t); n != 0 {
		t.Errorf("go ran %d times for an idle state read, want 0", n)
	}

	if res := startBuild(t, h); res.Refused {
		t.Fatalf("start = %+v, want accepted", res)
	}
	atStart := fake.goTool.runs(t)
	if state := readState(); state != ops.DevBuildStateRunning {
		t.Errorf("state = %q, want running", state)
	}
	if n := fake.goTool.runs(t); n != atStart {
		t.Errorf("go ran %d times after a running state read, want %d", n, atStart)
	}

	fake.release(t)
	awaitEnd(t, h)
}

func TestRoutes_FailedBuilds(t *testing.T) {
	t.Parallel()
	t.Run("exit code", func(t *testing.T) {
		t.Parallel()
		h := startServer(t, newFakeMake(t, "exit 3"), vitetest.WriteDevCheckout(t, true))
		startBuild(t, h)
		st := awaitEnd(t, h)
		if st.State != ops.DevBuildStateFailed || st.ExitCode == nil || *st.ExitCode != 3 || st.Reason != "" {
			t.Errorf("read = %+v, want failed with exit code 3", st)
		}
	})
	t.Run("no make", func(t *testing.T) {
		t.Parallel()
		fake := newFakeMake(t, "")
		h := startServer(t, fake, vitetest.WriteDevCheckout(t, true),
			servertest.WithEnv("PATH="+fake.goTool.bin))
		if res := startBuild(t, h); res.Refused {
			t.Fatalf("start = %+v, want accepted", res)
		}
		st := awaitEnd(t, h)
		if st.State != ops.DevBuildStateFailed || st.ExitCode != nil || st.Reason != "make not found" || st.EndedAgoMs == nil {
			t.Errorf("read = %+v, want failed, make not found, no exit code", st)
		}
	})
}

func TestRoutes_NoCheckout(t *testing.T) {
	t.Parallel()
	h := startServer(t, newFakeMake(t, "exit 0"), "")

	res := startBuild(t, h)

	if !res.Refused || res.Reason != ops.ReasonDevBuildNoCheckout || res.Message == "" {
		t.Errorf("start = %+v, want refused %s", res, ops.ReasonDevBuildNoCheckout)
	}
	if st := readBuild(t, h); !reflect.DeepEqual(st, ops.DevBuildStatus{State: ops.DevBuildStateIdle}) {
		t.Errorf("read = %+v, want idle", st)
	}
}

// startReloadable runs a server on checkout and returns a func that reloads it
// with another Dev checkout, "" for none.
func startReloadable(t *testing.T, fake fakeMake, checkout string) (*servertest.Harness, func(string)) {
	t.Helper()
	store, cfg := t.TempDir(), filepath.Join(t.TempDir(), "config.json")
	write := func(dir string) {
		servertest.WriteConfig(t, cfg, store, map[string]any{"server": map[string]any{"web": map[string]any{"dev-dir": dir}}})
	}
	write(checkout)
	opts := append(buildOptions(fake, checkout), servertest.WithConfigFile(cfg))
	h := servertest.StartWithStore(t, store, opts...)
	return h, func(dir string) {
		t.Helper()
		write(dir)
		servertest.Reload(t, h)
	}
}

// assertIdleFor checks that the read shows nothing of any build, only checkout.
func assertIdleFor(t *testing.T, h *servertest.Harness, checkout string) {
	t.Helper()
	st := readBuild(t, h)
	// The target is the current checkout's, whatever the build state.
	st.InstallTarget, st.RestartBinary, st.OffCode, st.OffReason = "", "", "", ""
	if want := (ops.DevBuildStatus{State: ops.DevBuildStateIdle, Checkout: checkout}); !reflect.DeepEqual(st, want) {
		t.Errorf("read = %+v, want %+v", st, want)
	}
}

func TestRoutes_AResultShowsOnlyWithItsCheckout(t *testing.T) {
	t.Parallel()
	first, second := vitetest.WriteDevCheckout(t, true), vitetest.WriteDevCheckout(t, true)
	h, setCheckout := startReloadable(t, newFakeMake(t, "echo built"), first)
	if res := startBuild(t, h); res.Refused {
		t.Fatalf("start = %+v", res)
	}
	done := awaitEnd(t, h)

	setCheckout(second)
	assertIdleFor(t, h, second)
	setCheckout("")
	assertIdleFor(t, h, "")

	setCheckout(first)
	st := readBuild(t, h)
	// The time since the end grows between reads.
	st.EndedAgoMs, done.EndedAgoMs = nil, nil
	if !reflect.DeepEqual(st, done) || st.LogPath == "" || st.ExitCode == nil || len(st.Output) == 0 {
		t.Errorf("read = %+v, want the result %+v again", st, done)
	}
}

func TestRoutes_WebSessionBuildsWithDevModeOn(t *testing.T) {
	t.Parallel()
	h := startServer(t, newFakeMake(t, "exit 0"), vitetest.WriteDevCheckout(t, true),
		servertest.WithViteLauncher(vitetest.NewFakeVite()),
		func(c *server.Config) { c.WebAddr, c.Settings.WebDevFrontend = "127.0.0.1:0", true })
	snap, err := h.Client.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snap.Dev.State == wire.DevStateOff {
		t.Fatalf("Dev mode is off: %+v", snap.Dev)
	}
	base := h.Server.WebURL()
	cookie := servertest.Login(t, h.StateDir, base)

	code, body := servertest.WebPostJSON(t, base+"/v1/dev-build/start", "{}", cookie, "", servertest.JSONPost(base))
	var res ops.DevBuildStartResult
	if err := json.Unmarshal([]byte(body), &res); err != nil || code != http.StatusOK || res.Refused {
		t.Fatalf("web start = %d %s", code, body)
	}

	awaitEnd(t, h)
	code, body = servertest.WebDoCookie(t, http.MethodGet, base+"/v1/dev-build", cookie)
	// Raw keys: a client must tell exit code 0 from no exit code.
	var raw map[string]any
	if err := json.Unmarshal([]byte(body), &raw); err != nil || code != http.StatusOK {
		t.Fatalf("web read = %d %s", code, body)
	}
	if exit, ok := raw["exit_code"]; !ok || exit != float64(0) {
		t.Errorf("web read %s: want exit_code 0", body)
	}
	if _, ok := raw["ended_ago_ms"]; !ok {
		t.Errorf("web read %s: want ended_ago_ms", body)
	}
}
