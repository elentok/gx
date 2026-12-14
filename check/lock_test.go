package check

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// TestLockHolderProcess is the child of TestFullLock_KilledHolderReleases: it
// takes the lock, says so and waits to be killed.
func TestLockHolderProcess(t *testing.T) {
	dir := os.Getenv("GX_TEST_LOCK_HOLD")
	if dir == "" {
		t.Skip("child process only")
	}
	if _, err := AcquireFullLock(dir, "", LockExclusive, nil); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "held"), nil, 0o644)
	time.Sleep(time.Minute)
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestFullLock_KilledHolderReleases(t *testing.T) {
	dir := t.TempDir()
	child := exec.Command(os.Args[0], "-test.run=^TestLockHolderProcess$")
	child.Env = append(os.Environ(), "GX_TEST_LOCK_HOLD="+dir)
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	defer child.Process.Kill()
	waitFor(t, "child to hold the lock", func() bool { _, err := os.Stat(filepath.Join(dir, "held")); return err == nil })

	got := make(chan *FullLock)
	go func() {
		l, err := AcquireFullLock(dir, "/wt", LockExclusive, nil)
		if err != nil {
			t.Error(err)
		}
		got <- l
	}()
	waitFor(t, "a waiting file", func() bool { return len(ReadWaiting(dir)) == 1 })
	if w := ReadWaiting(dir)[0]; w.PID != os.Getpid() {
		t.Errorf("waiting pid = %d, want %d", w.PID, os.Getpid())
	} else if w.Root != "/wt" {
		t.Errorf("waiting root = %q, want /wt", w.Root)
	}
	select {
	case <-got:
		t.Fatal("lock taken while the child holds it")
	case <-time.After(100 * time.Millisecond):
	}
	child.Process.Kill()
	select {
	case l := <-got:
		defer l.Release()
		if l.Waited <= 0 {
			t.Error("Waited not set")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("lock not released by the killed holder")
	}
	if w := ReadWaiting(dir); len(w) != 0 {
		t.Errorf("waiting state left after the lock was taken: %+v", w)
	}
}

func TestFullLock_WaitLineNamesHolderAndClears(t *testing.T) {
	dir := t.TempDir()
	first, err := AcquireFullLock(dir, "", LockExclusive, nil)
	if err != nil {
		t.Fatal(err)
	}
	first.SetRun("RUN-A")
	var out syncBuf
	got := make(chan *FullLock)
	go func() {
		l, _ := AcquireFullLock(dir, "", LockExclusive, &out)
		got <- l
	}()
	waitFor(t, "the wait line", func() bool { return strings.Contains(out.String(), "RUN-A") })
	if w := ReadWaiting(dir); len(w) != 1 || w[0].HeldBy != "RUN-A" {
		t.Errorf("waiting = %+v, want one held by RUN-A", w)
	}
	first.Release()
	l := <-got
	defer l.Release()
	if !strings.HasSuffix(out.String(), "\r\x1b[K") {
		t.Errorf("line not cleared: %q", out.String())
	}
}

func acquireAsync(t *testing.T, dir string, mode LockMode) chan *FullLock {
	t.Helper()
	got := make(chan *FullLock, 1)
	go func() {
		l, err := AcquireFullLock(dir, "", mode, nil)
		if err != nil {
			t.Error(err)
		}
		got <- l
	}()
	return got
}

func mustAcquire(t *testing.T, dir string, mode LockMode) *FullLock {
	t.Helper()
	select {
	case l := <-acquireAsync(t, dir, mode):
		return l
	case <-time.After(5 * time.Second):
		t.Fatal("acquire did not return")
		return nil
	}
}

func neverBefore(t *testing.T, ch chan *FullLock, why string) {
	t.Helper()
	select {
	case <-ch:
		t.Fatal(why)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestFullLock_SharedHoldersRunTogetherExclusiveWaitsForAll(t *testing.T) {
	dir := t.TempDir()
	a := mustAcquire(t, dir, LockShared)
	b := mustAcquire(t, dir, LockShared)
	if a.Waited != 0 || b.Waited != 0 {
		t.Errorf("shared acquires waited: %v %v", a.Waited, b.Waited)
	}
	ex := acquireAsync(t, dir, LockExclusive)
	waitFor(t, "the exclusive waiting file", func() bool { return len(ReadWaiting(dir)) == 1 })
	a.Release()
	neverBefore(t, ex, "exclusive started while a shared holder runs")
	b.Release()
	l := <-ex
	l.Release()
}

func TestFullLock_NewSharedDoesNotStarveExclusiveWaiter(t *testing.T) {
	dir := t.TempDir()
	first := mustAcquire(t, dir, LockShared)
	ex := acquireAsync(t, dir, LockExclusive)
	waitFor(t, "the exclusive waiting file", func() bool { return len(ReadWaiting(dir)) == 1 })
	late := acquireAsync(t, dir, LockShared)
	waitFor(t, "the late shared waiting file", func() bool { return len(ReadWaiting(dir)) == 2 })
	neverBefore(t, late, "late shared ran before the exclusive waiter")
	first.Release()
	exl := <-ex
	neverBefore(t, late, "late shared ran while exclusive holds")
	exl.Release()
	l := <-late
	l.Release()
	if w := ReadWaiting(dir); len(w) != 0 {
		t.Errorf("waiting files left: %+v", w)
	}
}

func TestFullLock_SharedHolderDoesNotHoldIntentLock(t *testing.T) {
	dir := t.TempDir()
	s := mustAcquire(t, dir, LockShared)
	defer s.Release()
	f, err := os.OpenFile(filepath.Join(dir, checkIntentName), os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Errorf("intent lock held by a shared holder: %v", err)
	}
}

func TestFullLock_SharedReleaseKeepsAnotherHoldersFile(t *testing.T) {
	dir := t.TempDir()
	a := mustAcquire(t, dir, LockShared)
	b := mustAcquire(t, dir, LockShared)
	defer b.Release()
	a.SetRun("RUN-A")
	data, _ := json.Marshal(holder{PID: os.Getpid() + 1, Run: "RUN-OTHER"})
	os.WriteFile(filepath.Join(dir, checkHolderName), data, 0o644)
	a.Release()
	if _, err := os.Stat(filepath.Join(dir, checkHolderName)); err != nil {
		t.Errorf("holder file of another process removed: %v", err)
	}
}

func TestFullLock_ExclusiveHoldsIntentLock(t *testing.T) {
	dir := t.TempDir()
	ex := mustAcquire(t, dir, LockExclusive)
	f, _ := os.OpenFile(filepath.Join(dir, checkIntentName), os.O_RDWR, 0o644)
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err == nil {
		t.Error("intent lock free while exclusive holds")
	}
	ex.Release()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Errorf("intent lock held after release: %v", err)
	}
}

func TestReadWaiting_DeadPidIsNotAccepted(t *testing.T) {
	dir := t.TempDir()
	p := exec.Command("true")
	if err := p.Run(); err != nil {
		t.Fatal(err)
	}
	wdir := filepath.Join(dir, checkWaitingDir)
	os.MkdirAll(wdir, 0o755)
	data, _ := json.Marshal(Waiting{PID: p.Process.Pid})
	os.WriteFile(filepath.Join(wdir, strconv.Itoa(p.Process.Pid)+".json"), data, 0o644)
	if w := ReadWaiting(dir); len(w) != 0 {
		t.Errorf("dead waiter accepted: %+v", w)
	}
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }
