package projectlock

import (
	"bufio"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/config"
)

func makeProject(t *testing.T) (projectDir, ticketPath string) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	projectDir = filepath.Join(t.TempDir(), "proj")
	issues := filepath.Join(projectDir, "epic", "issues")
	if err := os.MkdirAll(issues, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projectDir, projectFile), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	return projectDir, filepath.Join(issues, "01-a.md")
}

// A Codex sandbox is granted only the locks dir, so a lock file anywhere else
// in the state dir cannot be opened from inside it.
func TestLockFileLivesInLocksDir(t *testing.T) {
	_, ticketPath := makeProject(t)
	unlock, err := Shared(ticketPath)
	if err != nil {
		t.Fatal(err)
	}
	unlock()

	state := filepath.Join(os.Getenv("XDG_STATE_HOME"), "gx")
	for pattern, want := range map[string]int{
		filepath.Join(state, "locks", "gx-project-*.lock"): 1,
		filepath.Join(state, "gx-project-*.lock"):          0,
	} {
		got, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != want {
			t.Errorf("%s matches %v, want %d", pattern, got, want)
		}
	}
}

// blocked reports whether fn is still waiting after d.
func blocked(d time.Duration, fn func()) (isBlocked bool, done <-chan struct{}) {
	ch := make(chan struct{})
	go func() { fn(); close(ch) }()
	select {
	case <-ch:
		return false, ch
	case <-time.After(d):
		return true, ch
	}
}

func TestExclusiveBlocksShared(t *testing.T) {
	dir, tp := makeProject(t)
	unlockEx, err := Exclusive(dir)
	if err != nil {
		t.Fatal(err)
	}
	isBlocked, done := blocked(100*time.Millisecond, func() {
		u, err := Shared(tp)
		if err == nil {
			u()
		}
	})
	if !isBlocked {
		t.Fatal("shared lock was granted while exclusive was held")
	}
	unlockEx()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("shared lock did not proceed after release")
	}
}

func TestRelativeExclusiveBlocksAbsoluteShared(t *testing.T) {
	dir, tp := makeProject(t)
	t.Chdir(filepath.Dir(dir))
	unlockEx, err := Exclusive(filepath.Base(dir))
	if err != nil {
		t.Fatal(err)
	}
	isBlocked, done := blocked(100*time.Millisecond, func() {
		u, err := Shared(tp)
		if err == nil {
			u()
		}
	})
	if !isBlocked {
		t.Fatal("shared lock was granted while the relative exclusive lock was held")
	}
	unlockEx()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("shared lock did not proceed after release")
	}
}

func TestSharedDoesNotBlockShared(t *testing.T) {
	_, tp := makeProject(t)
	u1, err := Shared(tp)
	if err != nil {
		t.Fatal(err)
	}
	defer u1()
	isBlocked, _ := blocked(500*time.Millisecond, func() {
		u2, err := Shared(tp)
		if err == nil {
			u2()
		}
	})
	if isBlocked {
		t.Fatal("second shared lock blocked")
	}
}

func TestLockFileStaysOutOfProjectDir(t *testing.T) {
	dir, tp := makeProject(t)
	u, err := Shared(tp)
	if err != nil {
		t.Fatal(err)
	}
	u()
	lp, err := lockPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	if rel, err := filepath.Rel(dir, lp); err == nil && !strings.HasPrefix(rel, "..") {
		t.Fatalf("lock file %s is inside the project dir", lp)
	}
	var found []string
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, _ error) error {
		if strings.HasSuffix(p, ".lock") {
			found = append(found, p)
		}
		return nil
	})
	if len(found) > 0 {
		t.Fatalf("lock files in project dir: %v", found)
	}
}

func TestLockPathIgnoresTMPDIR(t *testing.T) {
	dir, _ := makeProject(t)
	t.Setenv("TMPDIR", t.TempDir())
	a, err := lockPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", t.TempDir())
	b, err := lockPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("lock path follows TMPDIR: %s vs %s", a, b)
	}
	state, err := config.StateDir()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(a) != Dir(state) {
		t.Fatalf("lock %s is not in the locks dir of state dir %s", a, state)
	}
}

func TestLockPathStateDirErrorIsReturned(t *testing.T) {
	dir, _ := makeProject(t)
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_STATE_HOME", blocker)
	if _, err := Exclusive(dir); err == nil {
		t.Fatal("expected an error when the state dir cannot be created")
	}
}

func TestOtherProjectDoesNotWait(t *testing.T) {
	dirA, _ := makeProject(t)
	_, tpB := makeProject(t)
	u, err := Exclusive(dirA)
	if err != nil {
		t.Fatal(err)
	}
	defer u()
	isBlocked, _ := blocked(500*time.Millisecond, func() {
		u2, err := Shared(tpB)
		if err == nil {
			u2()
		}
	})
	if isBlocked {
		t.Fatal("write to another project waited")
	}
}

func TestSharedLocksFromAnyPathUnderTheProject(t *testing.T) {
	dir, tp := makeProject(t)
	epic := filepath.Join(dir, "epic")
	for name, path := range map[string]string{
		"project dir":    dir,
		"epic dir":       epic,
		"epic ticket.md": filepath.Join(epic, "ticket.md"),
		"ticket":         tp,
		"missing path":   filepath.Join(dir, "new-epic", "issues", "01-a.md"),
	} {
		t.Run(name, func(t *testing.T) {
			unlockEx, err := Exclusive(dir)
			if err != nil {
				t.Fatal(err)
			}
			isBlocked, done := blocked(100*time.Millisecond, func() {
				if u, err := Shared(path); err == nil {
					u()
				}
			})
			unlockEx()
			<-done
			if !isBlocked {
				t.Fatalf("Shared(%s) took no lock", path)
			}
		})
	}
}

func TestSharedStopsAtTheNearestProject(t *testing.T) {
	outer, _ := makeProject(t)
	inner := filepath.Join(outer, "inner")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inner, projectFile), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	unlockEx, err := Exclusive(outer)
	if err != nil {
		t.Fatal(err)
	}
	defer unlockEx()
	isBlocked, _ := blocked(500*time.Millisecond, func() {
		if u, err := Shared(filepath.Join(inner, "epic", "ticket.md")); err == nil {
			u()
		}
	})
	if isBlocked {
		t.Fatal("Shared locked a project above the nearest one")
	}
}

func TestPathOutsideStoreTakesNoLock(t *testing.T) {
	root := t.TempDir()
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	u, err := Shared(filepath.Join(root, ".scratch", "epic", "issues", "01-a.md"))
	if err != nil {
		t.Fatal(err)
	}
	u()
	got, err := filepath.Glob(filepath.Join(state, "gx", "locks", "*.lock"))
	if err != nil || len(got) != 0 {
		t.Fatalf("lock files = %v, %v; want none", got, err)
	}
}

func TestWaitHookFiresOnce(t *testing.T) {
	dir, tp := makeProject(t)
	defer SetWaitHookDelayForTest(50 * time.Millisecond)()
	var calls atomic.Int32
	var got atomic.Value
	defer SetWaitHook(func(project string) { calls.Add(1); got.Store(project) })()

	unlockEx, err := Exclusive(dir)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		u, err := Shared(tp)
		if err == nil {
			u()
		}
		close(done)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for calls.Load() == 0 && time.Now().Before(deadline) {
		runtime.Gosched()
	}
	unlockEx()
	<-done
	if n := calls.Load(); n != 1 {
		t.Fatalf("hook calls = %d, want 1", n)
	}
	if got.Load() != "proj" {
		t.Fatalf("hook project = %v, want proj", got.Load())
	}
}

func TestSweepRemovesOnlyOldUnheldLockFiles(t *testing.T) {
	makeProject(t)
	state := filepath.Join(os.Getenv("XDG_STATE_HOME"), "gx")
	if err := os.MkdirAll(Dir(state), 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	file := func(dir, name string, age time.Duration) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		mtime := now.Add(-age)
		if err := os.Chtimes(path, mtime, mtime); err != nil {
			t.Fatal(err)
		}
		return path
	}
	old := 4 * 24 * time.Hour
	removed := []string{
		file(Dir(state), "gx-project-aa.lock", old),
		// Where older gx builds kept them.
		file(state, "gx-project-bb.lock", old),
	}
	kept := []string{
		file(Dir(state), "gx-project-young.lock", 2*24*time.Hour),
		file(Dir(state), "other.lock", old),
		file(state, "server.lock", old),
		file(state, "gx-project-cc.json", old),
	}
	for name, how := range map[string]int{"shared": syscall.LOCK_SH, "exclusive": syscall.LOCK_EX} {
		path := file(Dir(state), "gx-project-"+name+".lock", old)
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := syscall.Flock(int(f.Fd()), how); err != nil {
			t.Fatal(err)
		}
		kept = append(kept, path)
	}

	n, err := Sweep(state, now)
	if err != nil || n != len(removed) {
		t.Errorf("Sweep = %d, %v; want %d", n, err, len(removed))
	}
	for _, path := range removed {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s was kept (%v)", path, err)
		}
	}
	for _, path := range kept {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s was removed: %v", path, err)
		}
	}
}

func TestSweepOfAMissingStateDirRemovesNothing(t *testing.T) {
	if n, err := Sweep(filepath.Join(t.TempDir(), "none"), time.Now()); n != 0 || err != nil {
		t.Fatalf("Sweep = %d, %v; want 0, nil", n, err)
	}
}

func TestReleaseKeepsTheLockFile(t *testing.T) {
	dir, _ := makeProject(t)
	unlock, err := Exclusive(dir)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	path, err := lockPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

// A waiter that opened the file before a sweep unlinked it must not end up
// holding a lock no later caller can see.
func TestAcquireAfterUnlinkLocksTheFileAtThePath(t *testing.T) {
	dir, _ := makeProject(t)
	path, err := lockPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	holder, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close()
	if err := syscall.Flock(int(holder.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	defer SetWaitHookDelayForTest(time.Millisecond)()
	waiting := make(chan struct{})
	defer SetWaitHook(func(string) { close(waiting) })()

	type result struct {
		unlock func()
		err    error
	}
	got := make(chan result, 1)
	go func() {
		unlock, err := Exclusive(dir)
		got <- result{unlock, err}
	}()
	select {
	case <-waiting:
	case <-time.After(5 * time.Second):
		t.Fatal("acquire never waited")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	holder.Close()
	var r result
	select {
	case r = <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("acquire did not return")
	}
	if r.err != nil {
		t.Fatal(r.err)
	}
	defer r.unlock()

	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("no lock file at the path: %v", err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_SH|syscall.LOCK_NB); err != syscall.EWOULDBLOCK {
		t.Fatalf("file at the path is not locked: %v", err)
	}
}

// TestHelperHoldExclusive is the child process: it takes the lock, says so,
// then waits to be killed.
func TestHelperHoldExclusive(t *testing.T) {
	dir := os.Getenv("PROJECTLOCK_HOLD")
	if dir == "" {
		t.Skip("child helper")
	}
	if _, err := Exclusive(dir); err != nil {
		t.Fatal(err)
	}
	os.Stdout.WriteString("locked\n")
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	<-stop
}

func TestExclusiveReleasesWhenHolderDies(t *testing.T) {
	dir, tp := makeProject(t)
	cmd := exec.Command(os.Args[0], "-test.run=TestHelperHoldExclusive$")
	cmd.Env = append(os.Environ(), "PROJECTLOCK_HOLD="+dir)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		if sc.Text() == "locked" {
			break
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	isBlocked, done := blocked(100*time.Millisecond, func() {
		u, err := Shared(tp)
		if err == nil {
			u()
		}
	})
	if !isBlocked {
		t.Fatal("shared lock granted while child held exclusive")
	}
	cmd.Process.Kill()
	cmd.Wait()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("lock not released after holder died")
	}
}
