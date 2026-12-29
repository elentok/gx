package fixturetest

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/syshealth"
	"github.com/elentok/gx/testutil"
)

// A direct fixture watches its parent while it builds and seeds, not only once
// it is ready. A make that never ends holds it in the web build.
func TestFixture_ParentDeathWhileBuildingEndsItAndRemovesTheRoot(t *testing.T) {
	tools := t.TempDir()
	makePID := filepath.Join(tools, "make.pid")
	writeTool(t, tools, "make", "echo $$ > "+makePID+".tmp\nmv "+makePID+".tmp "+makePID+"\nexec sleep 300\n")
	roots := shortRootDir(t)

	parent, fixture, err := launchUnderShell(toolEnv(tools, roots), "--web-build", "ready")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = parent.Process.Kill()
		_ = syscall.Kill(fixture, syscall.SIGKILL)
	})
	var build int
	testutil.WaitFor(t, 20*time.Second, "the fixture to reach its web build", func() bool {
		raw, err := os.ReadFile(makePID)
		build, _ = strconv.Atoi(strings.TrimSpace(string(raw)))
		return err == nil && build > 0
	})
	t.Cleanup(func() { _ = syscall.Kill(build, syscall.SIGKILL) })

	_ = parent.Process.Kill()
	_ = parent.Wait()

	testutil.WaitFor(t, 15*time.Second, "the fixture and its build to exit after its parent died", func() bool {
		return !syshealth.PidAlive(fixture) && !syshealth.PidAlive(build)
	})
	assertEmpty(t, roots)
}

// Whoever read the fixture's output may be gone with its parent. A write to the
// broken pipe must not kill the fixture before it removes its root.
func TestFixture_BrokenOutputPipeStillRemovesTheRoot(t *testing.T) {
	tools := t.TempDir()
	writeTool(t, tools, "make", "exit 0\n") // the fixture then reports the build on stderr
	writeTool(t, tools, "go", "exit 1\n")   // and ends at the next build
	roots := shortRootDir(t)

	state, err := runWithBrokenOutput(toolEnv(tools, roots), "--web-build", "ready")

	if state == nil || state.ExitCode() != 1 {
		t.Errorf("fixture ended with %v, want exit 1", err)
	}
	assertEmpty(t, roots)
}

func writeTool(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
}

// shortRootDir is a TMPDIR short enough that the fixture makes its root in it.
func shortRootDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "gxp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func toolEnv(tools, tmp string) []string {
	return append(os.Environ(), "TMPDIR="+tmp, "PATH="+tools+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func assertEmpty(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		t.Errorf("the fixture left %s behind", e.Name())
	}
}
