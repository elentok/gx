package fixturectl

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/stableroot"
)

func writeRecord(t *testing.T, base, dir, body string) {
	t.Helper()
	d := filepath.Join(base, dir)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, pidFileName), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// fake is a fixture record whose process the test started.
type fake struct {
	root  string
	pid   int
	ended <-chan struct{}
}

// scanDir is a dir to look for fixtures in, with symlinks resolved as processes
// name their roots.
func scanDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(testutil.ShortDir(t))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// liveFixture is a fixture of /w/mine: a process that holds the lock in its root.
func liveFixture(t *testing.T, base, dir string, stopFile bool) fake {
	t.Helper()
	root := filepath.Join(base, dir)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	lock, err := os.Create(filepath.Join(root, "fixture.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	pid, ended := testutil.StartSleeper(t, lock, "")
	writeRecord(t, base, dir, fmt.Sprintf(`{"pid":%d,"scenario":"ready","worktree":"/w/mine","stop_file":%t}`, pid, stopFile))
	return fake{root: root, pid: pid, ended: ended}
}

// deadFixture is the record a killed fixture left, under a pid no process has.
func deadFixture(t *testing.T, base, dir string) fake {
	t.Helper()
	writeRecord(t, base, dir, `{"pid":999999999,"scenario":"ready","worktree":"/w/mine","stop_file":true}`)
	return fake{root: filepath.Join(base, dir), pid: 999999999}
}

// endOnRequest ends f as a real fixture does once it sees the stop request.
func endOnRequest(t *testing.T, f fake) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	stopWatch, err := WatchStop(ctx, f.root, func() {
		_ = os.RemoveAll(f.root)
		_ = syscall.Kill(f.pid, syscall.SIGKILL)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); stopWatch() })
}

func testStopper(out io.Writer) stopper {
	return stopper{
		out: out,
		signal: func(pid int) error {
			return fmt.Errorf("unexpected signal to %d", pid)
		},
		limit:  time.Hour,
		reaper: stableroot.Reaper{Timeout: 5 * time.Second},
	}
}

func stopWithin(t *testing.T, s stopper, target, base string) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- s.stop(target, "/w/mine", []string{base}) }()
	select {
	case err := <-done:
		return err
	case <-time.After(20 * time.Second):
		t.Fatal("stop did not return")
		return nil
	}
}

func assertGone(t *testing.T, root string) {
	t.Helper()
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Errorf("stat %s = %v, want not exist", root, err)
	}
}

func assertEnded(t *testing.T, ended <-chan struct{}) {
	t.Helper()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Error("the process is still running")
	}
}

func assertSays(t *testing.T, out *bytes.Buffer, want string) {
	t.Helper()
	if !strings.Contains(out.String(), want) {
		t.Errorf("output = %q, want it to hold %q", out, want)
	}
}

func TestStopFixture_ReturnsOnceTheFixtureIsGone(t *testing.T) {
	base := scanDir(t)
	f := liveFixture(t, base, "gxf1", true)
	// A log follower outlives the fixture; the hour's limit must not delay it.
	_, follower := testutil.StartSleeper(t, nil, f.root+"/log")
	endOnRequest(t, f)
	var out bytes.Buffer

	if err := stopWithin(t, testStopper(&out), strconv.Itoa(f.pid), base); err != nil {
		t.Fatal(err)
	}

	assertSays(t, &out, fmt.Sprintf("stopped ready (pid %d)", f.pid))
	assertGone(t, f.root)
	assertEnded(t, f.ended)
	assertEnded(t, follower)
}

// A fixture whose stop watcher failed records no stop_file and gets SIGTERM.
func TestStopFixture_SignalsAFixtureWithoutStopFile(t *testing.T) {
	base := scanDir(t)
	f := liveFixture(t, base, "gxf1", false)
	s := testStopper(io.Discard)
	s.signal = func(pid int) error { return syscall.Kill(pid, syscall.SIGKILL) }

	if err := stopWithin(t, s, "ready", base); err != nil {
		t.Fatal(err)
	}

	assertEnded(t, f.ended)
	assertGone(t, f.root)
}

func TestStopFixture_CleansUpADeadFixture(t *testing.T) {
	base := scanDir(t)
	f := deadFixture(t, base, "gxf1")
	_, left := testutil.StartSleeper(t, nil, f.root+"/server")
	var out bytes.Buffer

	if err := stopWithin(t, testStopper(&out), "ready", base); err != nil {
		t.Fatal(err)
	}

	assertSays(t, &out, "had already died")
	assertGone(t, f.root)
	assertEnded(t, left)
}

func TestStopFixture_KillsAHungFixtureAfterTheLimit(t *testing.T) {
	base := scanDir(t)
	f := liveFixture(t, base, "gxf1", true)
	s := testStopper(io.Discard)
	s.limit = 200 * time.Millisecond

	if err := stopWithin(t, s, "ready", base); err != nil {
		t.Fatal(err)
	}

	assertEnded(t, f.ended)
	assertGone(t, f.root)
}

func TestStopFixture_NamesWhatSurvives(t *testing.T) {
	for _, hung := range []bool{true, false} {
		t.Run(fmt.Sprintf("hung=%t", hung), func(t *testing.T) {
			base := scanDir(t)
			var root string
			var survivor int
			if hung {
				f := liveFixture(t, base, "gxf1", true)
				root, survivor = f.root, f.pid
			} else {
				root = deadFixture(t, base, "gxf1").root
				survivor, _ = testutil.StartSleeper(t, nil, root+"/server")
			}
			s := testStopper(io.Discard)
			s.limit = 100 * time.Millisecond
			s.reaper = stableroot.Reaper{Kill: func(int) {}, Timeout: 100 * time.Millisecond}

			err := stopWithin(t, s, "ready", base)

			if err == nil || !strings.Contains(err.Error(), strconv.Itoa(survivor)) || !strings.Contains(err.Error(), root) {
				t.Errorf("err = %v, want one naming pid %d and %s", err, survivor, root)
			}
		})
	}
}

func TestStopFixture_StopsEveryMatch(t *testing.T) {
	base := scanDir(t)
	first, second := liveFixture(t, base, "gxf1", true), liveFixture(t, base, "gxf2", true)
	// Each ends only once both were asked, so waiting for one before asking the
	// next would end in a kill.
	s := testStopper(io.Discard)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	asked := make(chan struct{}, 2)
	for _, f := range []fake{first, second} {
		stopWatch, err := WatchStop(ctx, f.root, func() { asked <- struct{}{} })
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cancel(); stopWatch() })
	}
	go func() {
		<-asked
		<-asked
		for _, f := range []fake{first, second} {
			_ = syscall.Kill(f.pid, syscall.SIGKILL)
		}
	}()

	if err := stopWithin(t, s, "ready", base); err != nil {
		t.Fatal(err)
	}

	assertGone(t, first.root)
	assertGone(t, second.root)
}

func TestStopFixture_LeavesAStableRootAnotherRunOwns(t *testing.T) {
	base := scanDir(t)
	f := deadFixture(t, base, "gxf-stable")
	other, err := os.Create(f.root + ".lock")
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(other.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	_, theirs := testutil.StartSleeper(t, nil, f.root+"/server")

	if err := stopWithin(t, testStopper(io.Discard), "ready", base); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f.root); err != nil {
		t.Fatalf("the other run's root is gone: %v", err)
	}
	select {
	case <-theirs:
		t.Fatal("the other run's process was killed")
	default:
	}

	_ = other.Close()
	if err := stopWithin(t, testStopper(io.Discard), "ready", base); err != nil {
		t.Fatal(err)
	}
	assertGone(t, f.root)
	assertEnded(t, theirs)
}

func TestStopFixture_RefusesAnotherWorktree(t *testing.T) {
	base := t.TempDir()
	writeRecord(t, base, "gxf2", `{"pid":22,"scenario":"mixed","worktree":"/w/other","stop_file":true}`)
	err := testStopper(io.Discard).stop("mixed", "/w/mine", []string{base})
	if err == nil || !strings.Contains(err.Error(), "refusing to stop") || !strings.Contains(err.Error(), "/w/other") {
		t.Fatalf("err = %v, want a refusal naming the other worktree", err)
	}
	if _, err := os.Stat(filepath.Join(base, "gxf2", pidFileName)); err != nil {
		t.Errorf("the other worktree's record: %v", err)
	}
	if _, err := os.Stat(filepath.Join(base, "gxf2", stopFileName)); !os.IsNotExist(err) {
		t.Errorf("stat stop request = %v, want not exist", err)
	}
}

func TestStopFixture_NoMatch(t *testing.T) {
	err := testStopper(io.Discard).stop("ready", "/w/mine", []string{t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "no running fixture") {
		t.Fatalf("err = %v", err)
	}
}
