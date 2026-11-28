package webflows

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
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

// restartCheck is one running `restart-check` of the fake restart binary.
type restartCheck struct {
	out  []byte
	err  error
	done chan struct{}
}

// holdCheck starts a check under `hold` and waits for its marker held/<n>.
func (r *running) holdCheck(t *testing.T, n string) *restartCheck {
	t.Helper()
	c := &restartCheck{done: make(chan struct{})}
	cmd := exec.CommandContext(t.Context(), filepath.Join(r.RestartDir, "bin", "gx"), "restart-check")
	cmd.WaitDelay = time.Second
	go func() {
		defer close(c.done)
		c.out, c.err = cmd.CombinedOutput()
	}()
	if !testutil.Poll(10*time.Second, 20*time.Millisecond, func() bool {
		_, err := os.Stat(filepath.Join(r.RestartDir, "held", n))
		return err == nil
	}) {
		t.Fatalf("no marker held/%s", n)
	}
	return c
}

// release removes the marker held/<n> and returns what that check printed.
func (r *running) release(t *testing.T, n string, c *restartCheck) (string, error) {
	t.Helper()
	if err := os.Remove(filepath.Join(r.RestartDir, "held", n)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-c.done:
		return string(c.out), c.err
	case <-time.After(10 * time.Second):
		t.Fatalf("check %s did not end once released", n)
		return "", nil
	}
}

func TestDevBuildScenario_HeldChecksAnswerTheirStartContentsInAnyOrder(t *testing.T) {
	r := start(t, "dev-build")
	checkJSON := filepath.Join(r.RestartDir, "check.json")
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	remove := func(path string) {
		t.Helper()
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(r.RestartDir, "hold"), "")
	write(checkJSON, "older\n")
	older := r.holdCheck(t, "1")
	write(checkJSON, "newer\n")
	newer := r.holdCheck(t, "2")
	remove(checkJSON)
	failing := r.holdCheck(t, "3")
	remove(filepath.Join(r.RestartDir, "hold"))
	write(checkJSON, "later\n")

	if out, err := r.release(t, "2", newer); err != nil || out != "newer\n" {
		t.Errorf("newer check = %q, %v, want newer", out, err)
	}
	select {
	case <-older.done:
		t.Fatalf("older check ended while held: %q, %v", older.out, older.err)
	default:
	}
	if out, err := r.release(t, "1", older); err != nil || out != "older\n" {
		t.Errorf("older check = %q, %v, want older", out, err)
	}
	if out, err := r.release(t, "3", failing); err == nil {
		t.Errorf("check with no check.json = %q, want a failure", out)
	}
}

// server runs <dev_build_dir>/server with next to no environment, so what the
// verb needs comes from the script's vars file.
func (r *running) server(verb string) (string, error) {
	cmd := exec.Command(filepath.Join(r.DevBuildDir, "server"), verb)
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (r *running) mustServer(t *testing.T, verb string) string {
	t.Helper()
	out, err := r.server(verb)
	if err != nil {
		t.Fatalf("server %s: %v\n%s", verb, err, out)
	}
	return out
}

func (r *running) serverPID(t *testing.T) int {
	t.Helper()
	out := r.mustServer(t, "pid")
	pid, err := strconv.Atoi(out)
	if err != nil {
		t.Fatalf("server pid = %q: %v", out, err)
	}
	return pid
}

func waitGone(t *testing.T, pid int) {
	t.Helper()
	if !testutil.Poll(10*time.Second, 20*time.Millisecond, func() bool {
		return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
	}) {
		t.Fatalf("process %d is alive", pid)
	}
}

func TestDevBuildScenario_ServerScriptStopsStartsRestartsAndKills(t *testing.T) {
	r := start(t, "dev-build")
	first := r.serverPID(t)
	r.mustServer(t, "stop")
	waitGone(t, first)
	if out, err := r.server("pid"); err == nil {
		t.Errorf("pid of a stopped server = %q, want a failure", out)
	}

	r.mustServer(t, "start")
	second := r.serverPID(t)
	r.mustServer(t, "restart")
	third := r.serverPID(t)
	if second == first || third == second {
		t.Fatalf("pids = %d, %d, %d, want a new server after start and restart", first, second, third)
	}

	if st := r.devBuild(t); st.RestartBinary != filepath.Join(r.RestartDir, "bin", "gx") {
		t.Errorf("restart binary = %q, want the fake", st.RestartBinary)
	}
	r.control(t, "make.exit", "0\n")
	r.startDevBuild(t)
	r.waitDevBuildState(t, ops.DevBuildStateDone)
	if call := r.waitFields(t, "make.calls"); len(call) != 3 || call[2] != "install" {
		t.Errorf("make.calls = %q, want the restarted server's call of the fake make", call)
	}

	r.mustServer(t, "kill")
	waitGone(t, third)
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
