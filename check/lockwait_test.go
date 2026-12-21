package check

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/testutil"
)

func TestAcquireFullLock_OpensReadOnlyLockFiles(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root opens read-only files for writing")
	}
	dir := t.TempDir()
	for _, name := range []string{checkLockName, checkIntentName} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o444); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []LockMode{LockExclusive, LockShared} {
		mustAcquire(t, dir, mode).Release()
	}
	for _, name := range []string{checkLockName, checkIntentName} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || info.Mode().Perm() != 0o444 {
			t.Errorf("%s = %v, %v; want mode 0444 kept", name, info, err)
		}
	}
}

func TestAcquireFullLock_CreatesMissingLockFiles(t *testing.T) {
	dir := t.TempDir()
	mustAcquire(t, dir, LockExclusive).Release()
	for _, name := range []string{checkLockName, checkIntentName} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s not created: %v", name, err)
		}
	}
}

func TestEnsureFullLockFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	for range 2 {
		if err := EnsureFullLockFiles(dir); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{checkLockName, checkIntentName, checkWaitingDir} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s missing: %v", name, err)
		}
	}
	if WaitingDir(dir) != filepath.Join(dir, checkWaitingDir) {
		t.Errorf("WaitingDir = %s", WaitingDir(dir))
	}
}

type lockWaitCalls struct {
	mu     sync.Mutex
	waits  []bool
	waited []time.Duration
}

func (c *lockWaitCalls) hook(waiting bool, waited time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.waits, c.waited = append(c.waits, waiting), append(c.waited, waited)
}

func (c *lockWaitCalls) snapshot() ([]bool, []time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]bool(nil), c.waits...), append([]time.Duration(nil), c.waited...)
}

// lockWaitRepo is a repo whose test run takes the lock; go is a fake that
// exits at once.
func lockWaitRepo(t *testing.T) (repo string, env []string) {
	t.Helper()
	repo = testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "pkg/a.go", "package pkg\n")
	bin := t.TempDir()
	testutil.WriteFile(t, bin, "go", "#!/bin/sh\nexit 0\n")
	if err := os.Chmod(filepath.Join(bin, "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	return repo, append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestRun_OnLockWaitReportsTheWait(t *testing.T) {
	repo, env := lockWaitRepo(t)
	stateDir := t.TempDir()
	held := mustAcquire(t, stateDir, LockExclusive)
	calls := &lockWaitCalls{}
	done := make(chan error, 1)
	go func() {
		_, err := Run(Options{Dir: repo, DataDir: t.TempDir(), StateDir: stateDir, Kinds: []string{"test"}, Env: env, OnLockWait: calls.hook})
		done <- err
	}()
	waitFor(t, "the run to report waiting", func() bool { w, _ := calls.snapshot(); return len(w) == 1 && w[0] })
	held.Release()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	waits, waited := calls.snapshot()
	if len(waits) != 2 || waits[1] || waited[1] <= 0 {
		t.Errorf("calls = %v, waited %v; want true, then false with waited > 0", waits, waited)
	}
}

func TestRun_OnLockWaitNotCalledWithoutALock(t *testing.T) {
	repo, env := lockWaitRepo(t)
	calls := &lockWaitCalls{}
	_, err := Run(Options{Dir: repo, DataDir: t.TempDir(), Kinds: []string{"format"}, Env: env, OnLockWait: calls.hook})
	if err != nil {
		t.Fatal(err)
	}
	if waits, _ := calls.snapshot(); len(waits) != 0 {
		t.Errorf("hook called %v without a lock", waits)
	}
}

func TestLockStamp_WaitingThenHeld(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run.lock")
	hook := LockStamp(path)
	hook(true, 0)
	if w, h, _ := ReadLockStamp(path); !w || h {
		t.Errorf("waiting stamp read as waiting=%v held=%v", w, h)
	}
	hook(false, 1500*time.Millisecond)
	if w, h, d := ReadLockStamp(path); w || !h || d != 1500*time.Millisecond {
		t.Errorf("held stamp read as waiting=%v held=%v waited=%v", w, h, d)
	}
	for _, text := range []string{"", "held x", "held -3", "nonsense"} {
		_ = os.WriteFile(path, []byte(text), 0o644)
		if w, h, _ := ReadLockStamp(path); w || h {
			t.Errorf("%q read as waiting=%v held=%v", text, w, h)
		}
	}
	if LockStamp("") != nil {
		t.Error("an empty path should give no hook")
	}
}
