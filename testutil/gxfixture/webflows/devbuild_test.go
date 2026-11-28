package webflows

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

func (r *running) devBuild(t *testing.T) ops.DevBuildStatus {
	t.Helper()
	var st ops.DevBuildStatus
	r.Web(t).Get(t, "/v1/dev-build", &st)
	return st
}

func (r *running) startDevBuild(t *testing.T) {
	t.Helper()
	r.Web(t).Post(t, "/v1/dev-build/start", struct{}{})
}

func (r *running) waitDevBuild(t *testing.T, what string, ok func(ops.DevBuildStatus) bool) ops.DevBuildStatus {
	t.Helper()
	var got ops.DevBuildStatus
	if !testutil.Poll(30*time.Second, 50*time.Millisecond, func() bool {
		got = r.devBuild(t)
		return ok(got)
	}) {
		t.Fatalf("no Dev build with %s, last read %+v", what, got)
	}
	return got
}

func (r *running) waitDevBuildState(t *testing.T, want ops.DevBuildState) ops.DevBuildStatus {
	t.Helper()
	return r.waitDevBuild(t, "state "+string(want), func(st ops.DevBuildStatus) bool { return st.State == want })
}

// control writes one of the fakes' control files.
func (r *running) control(t *testing.T, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(r.DevBuildDir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// waitFields is the fields of the first line a fake wrote to name.
func (r *running) waitFields(t *testing.T, name string) []string {
	t.Helper()
	var got []byte
	if !testutil.Poll(30*time.Second, 50*time.Millisecond, func() bool {
		got, _ = os.ReadFile(filepath.Join(r.DevBuildDir, name))
		return strings.HasSuffix(string(got), "\n")
	}) {
		t.Fatalf("%s was never written: %q", name, got)
	}
	first, _, _ := strings.Cut(string(got), "\n")
	return strings.Fields(first)
}

func TestDevBuildScenario_RunsSucceedsAndFails(t *testing.T) {
	r := start(t, "dev-build")
	checkout := filepath.Join(r.DevBuildDir, "checkout")
	restartBinary := filepath.Join(r.RestartDir, "bin", "gx")
	idle := r.devBuild(t)
	if idle.State != ops.DevBuildStateIdle || idle.Checkout != checkout || idle.OffCode != "" {
		t.Fatalf("read = %+v, want idle on %s with Build allowed", idle, checkout)
	}
	if idle.InstallTarget != restartBinary || idle.RestartBinary != restartBinary {
		t.Errorf("target = %q, restart binary = %q, want both %q", idle.InstallTarget, idle.RestartBinary, restartBinary)
	}

	r.control(t, "make.out", "first part\n")
	r.startDevBuild(t)
	physical, err := filepath.EvalSymlinks(checkout)
	if err != nil {
		t.Fatal(err)
	}
	if call := r.waitFields(t, "make.calls"); len(call) != 3 || call[1] != physical || call[2] != "install" {
		t.Errorf("make.calls = %q, want <pid> %s install", call, physical)
	}
	hasLine := func(line string) func(ops.DevBuildStatus) bool {
		return func(st ops.DevBuildStatus) bool { return slices.Contains(st.Output, line) }
	}
	r.waitDevBuild(t, "the first part", hasLine("first part"))
	r.control(t, "make.out", "first part\nappended part\n")
	if st := r.waitDevBuild(t, "the appended part", hasLine("appended part")); st.State != ops.DevBuildStateRunning {
		t.Errorf("state = %q while make holds, want running", st.State)
	}
	r.control(t, "make.out", "first part\nappended part\nlast part\n")
	r.control(t, "make.exit", "0\n")
	done := r.waitDevBuildState(t, ops.DevBuildStateDone)
	if want := []string{"first part", "appended part", "last part"}; !slices.Equal(done.Output, want) {
		t.Errorf("output = %q, want %q", done.Output, want)
	}

	r.control(t, "make.exit", "2\n")
	r.startDevBuild(t)
	failed := r.waitDevBuildState(t, ops.DevBuildStateFailed)
	if failed.ExitCode == nil || *failed.ExitCode != 2 {
		t.Errorf("failed = %+v, want exit code 2", failed)
	}

	r.control(t, "go.fail", "scripted go list failure\n")
	off := r.devBuild(t)
	if off.OffCode != ops.ReasonDevBuildTargetUnknown || !strings.Contains(off.OffReason, "scripted go list failure") {
		t.Errorf("read = %+v, want %s with the go.fail text", off, ops.ReasonDevBuildTargetUnknown)
	}
}

func TestDevBuildScenario_CancelAndAMissingMake(t *testing.T) {
	r := start(t, "dev-build")
	r.control(t, "make.stubborn", "")
	r.startDevBuild(t)
	var pids []int
	for name, field := range map[string]int{"make.calls": 0, "make.child": 0} {
		fields := r.waitFields(t, name)
		pid, err := strconv.Atoi(fields[field])
		if err != nil {
			t.Fatalf("%s = %q: %v", name, fields, err)
		}
		pids = append(pids, pid)
	}
	r.Web(t).Post(t, "/v1/dev-build/cancel", struct{}{})
	r.waitDevBuildState(t, ops.DevBuildStateCancelled)
	for _, pid := range pids {
		// The killed child stays signalable until its new parent reaps it.
		if !testutil.Poll(10*time.Second, 20*time.Millisecond, func() bool {
			return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
		}) {
			t.Errorf("process %d of %v is alive after the cancel", pid, pids)
		}
	}

	fakeMake := filepath.Join(r.DevBuildDir, "bin", "make")
	if err := os.Rename(fakeMake, fakeMake+".gone"); err != nil {
		t.Fatal(err)
	}
	r.startDevBuild(t)
	failed := r.waitDevBuildState(t, ops.DevBuildStateFailed)
	if !strings.Contains(failed.Reason, "make not found") {
		t.Errorf("reason = %q, want make not found", failed.Reason)
	}
}

func TestDevBuildScenario_MismatchShapeTurnsBuildOff(t *testing.T) {
	r := startWith(t, "dev-build", nil, "--shape", "mismatch")
	st := r.devBuild(t)
	want := filepath.Join(r.DevBuildDir, "gobin", "gx")
	if st.OffCode != ops.ReasonDevBuildTargetMismatch || st.InstallTarget != want {
		t.Errorf("read = %+v, want %s with target %s", st, ops.ReasonDevBuildTargetMismatch, want)
	}
}

func TestDevBuildScenario_NoCheckoutShapeRefusesAStart(t *testing.T) {
	r := startWith(t, "dev-build", nil, "--shape", "no-checkout")
	data, ok := r.Web(t).Try(t, "/v1/dev-build/start", struct{}{})
	if want := fmt.Sprintf("%q:%q", "reason", ops.ReasonDevBuildNoCheckout); ok || !strings.Contains(data, want) {
		t.Errorf("start = %s (accepted %v), want a refusal with %s", data, ok, want)
	}
}
