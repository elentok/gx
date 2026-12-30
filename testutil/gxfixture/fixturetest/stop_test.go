package fixturetest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/syshealth"
	"github.com/elentok/gx/testutil"
)

func TestStop_ReturnsOnceAReadyFixtureIsGone(t *testing.T) {
	r := Start(t, "ready")
	root := r.Root()

	out, err := runStop(os.Environ(), r.cmd.Process.Pid)

	assertStopped(t, out, err, r.cmd.Process.Pid)
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Errorf("stat %s = %v, want not exist", root, err)
	}
	if left := processesUnder(root); left != "" {
		t.Errorf("processes still under %s: %s", root, left)
	}
}

func TestStop_ReturnsOnceASeedingFixtureIsGone(t *testing.T) {
	tools := t.TempDir()
	makePID := filepath.Join(tools, "make.pid")
	writeTool(t, tools, "make", "echo $$ > "+makePID+".tmp\nmv "+makePID+".tmp "+makePID+"\nexec sleep 300\n")
	roots := shortRootDir(t)
	env := toolEnv(tools, roots)
	parent, fixture, err := launchUnderShell(env, "--web-build", "ready")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(fixture, syscall.SIGKILL)
		_ = parent.Process.Kill()
		_ = parent.Wait()
	})
	var build int
	testutil.WaitFor(t, 20*time.Second, "the fixture to reach its web build", func() bool {
		raw, err := os.ReadFile(makePID)
		build, _ = strconv.Atoi(strings.TrimSpace(string(raw)))
		return err == nil && build > 0
	})
	t.Cleanup(func() { _ = syscall.Kill(build, syscall.SIGKILL) })

	out, err := runStop(env, fixture)

	assertStopped(t, out, err, fixture)
	assertEmpty(t, roots)
	// The shell reaps the fixture a moment after it exits.
	testutil.WaitFor(t, 5*time.Second, "the fixture and its build to be gone", func() bool {
		return !syshealth.PidAlive(fixture) && !syshealth.PidAlive(build)
	})
}

const ignoresSIGTERM = `package main

import (
	"fmt"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	signal.Ignore(syscall.SIGTERM)
	fmt.Println("{}")
	<-time.After(time.Hour) // stuck for good, not a wait of the test
}
`

// Not parallel: FixtureBin is a package variable.
func TestStop_StuckFixtureIsDumpedAndKilled(t *testing.T) {
	dir := t.TempDir()
	src, bin := filepath.Join(dir, "main.go"), filepath.Join(dir, "stuck")
	if err := os.WriteFile(src, []byte(ignoresSIGTERM), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("go", "build", "-o", bin, src).CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	old := FixtureBin
	FixtureBin = bin
	t.Cleanup(func() { FixtureBin = old })
	r, err := LaunchProc(t.Cleanup, "demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	err = r.waitExit(100 * time.Millisecond)

	if err == nil || !strings.Contains(err.Error(), "main.main") {
		t.Errorf("waitExit = %v, want the main.main block", err)
	}
	if err := syscall.Kill(r.cmd.Process.Pid, 0); err == nil {
		t.Errorf("pid %d is still alive", r.cmd.Process.Pid)
	}
}

func assertStopped(t *testing.T, out string, err error, pid int) {
	t.Helper()
	want := fmt.Sprintf("stopped ready (pid %d)", pid)
	if err != nil || !strings.Contains(out, want) {
		t.Errorf("stop = %v, output %q, want %q", err, out, want)
	}
}
