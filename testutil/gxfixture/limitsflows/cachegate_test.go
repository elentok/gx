package limitsflows

import (
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/gocachegate"
)

// gateWait is how long a test waits for something to happen; gateQuiet is how
// long it watches for something that must not. The scan sees every `go` process
// on the machine, so the wait is generous.
const (
	gateWait  = 60 * time.Second
	gateQuiet = 1500 * time.Millisecond
)

func (r *running) diskFree(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(r.DiskDir, "free"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

// stayFree fails if the free file changes while the gate should hold the clean.
func (r *running) stayFree(t *testing.T, want string) {
	t.Helper()
	time.Sleep(gateQuiet)
	if got := r.diskFree(t); got != want {
		t.Fatalf("free = %s, want %s: the clean ran while the gate was held", got, want)
	}
}

// cleanNow runs "Clean now" in the background and returns its output channel.
func (r *running) cleanNow() <-chan string {
	out := make(chan string, 1)
	go func() {
		cmd := exec.Command(fixturetest.GxBin, "server", "disk", "clean", "fixture disk")
		cmd.Env = r.Env
		b, _ := cmd.CombinedOutput()
		out <- string(b)
	}()
	return out
}

// Large: a clean could wipe the cache under a live Go build; only a real process holding the gate shows the clean waits.
func TestCacheGate_AGoProcessHoldsTheClean(t *testing.T) {
	r := start(t, "cache-gate")
	defer r.Stop(t)
	r.SetDisk(t, "free", "15G")
	r.waitDiskStatus(t, "fixture disk: 15G free")
	r.SetDisk(t, "clean", "25G")

	hold := filepath.Join(r.GateDir, "go-hold")
	if err := os.WriteFile(hold, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	goProc := exec.Command(filepath.Join(r.GateDir, "bin", "go"), "build")
	if err := goProc.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	defer func() {
		if !waited {
			_ = goProc.Process.Kill()
			_ = goProc.Wait()
		}
	}()
	started := filepath.Join(r.GateDir, "go-started")
	for deadline := time.Now().Add(gateWait); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the fake go never started")
		}
	}

	done := r.cleanNow()
	r.stayFree(t, "15G")
	if err := os.Remove(hold); err != nil {
		t.Fatal(err)
	}
	waited = true
	if err := goProc.Wait(); err != nil {
		t.Fatal(err)
	}

	select {
	case out := <-done:
		if !strings.Contains(out, "25G free now") {
			t.Errorf("clean output = %q, want 25G free now", out)
		}
	case <-time.After(gateWait):
		t.Fatal("Clean now never ended after the go process ended")
	}
}

// Large: with the server stopped, a CLI clean could skip the on-disk registration and wipe the cache mid-build;
// only a second real process reads that registration.
func TestCacheGate_GoCleanCacheWithTheServerStoppedWaitsForARegisteredBuild(t *testing.T) {
	r := start(t, "cache-gate")
	defer r.Stop(t)
	// Only the server stops; the fixture keeps its state dir and fake go.
	r.Gx(t, "server", "stop")

	release := gocachegate.Register(r.StateDir)
	cmd := exec.Command(fixturetest.GxBin, "brief", "go-clean-cache")
	cmd.Dir = t.TempDir()
	cmd.Env = append(append([]string{}, r.Env...), "PATH="+filepath.Join(r.GateDir, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	done := make(chan string, 1)
	go func() {
		b, _ := cmd.CombinedOutput()
		done <- string(b)
	}()

	time.Sleep(gateQuiet)
	logPath := filepath.Join(r.GateDir, "go-clean.log")
	if _, err := os.Stat(logPath); err == nil {
		t.Fatal("go clean ran while the build was registered")
	}
	release()

	select {
	case out := <-done:
		if !strings.Contains(out, "done") {
			t.Errorf("output = %q, want done", out)
		}
	case <-time.After(gateWait):
		t.Fatal("go-clean-cache never ended after the build ended")
	}
	if b, err := os.ReadFile(logPath); err != nil || !strings.Contains(string(b), "clean -cache") {
		t.Errorf("go-clean.log = %q, %v; want a clean -cache", b, err)
	}
}
