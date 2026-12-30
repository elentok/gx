package brief

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/check/checklock"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/testutil"
)

type briefRun struct {
	out  string
	code int
}

func startBrief(t *testing.T, cwd string, args ...string) <-chan briefRun {
	t.Helper()
	done := make(chan briefRun, 1)
	go func() {
		out, code := runBriefCmd(t, cwd, args...)
		done <- briefRun{out, code}
	}()
	return done
}

func testStateDir(t *testing.T) string {
	t.Helper()
	dir, err := config.DirsFrom(cmdtest.EnvFor(t)).StateDir()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// holdCheckLock takes the check lock and returns its release, which also runs
// at the end of the test.
func holdCheckLock(t *testing.T, mode checklock.LockMode) (release func()) {
	t.Helper()
	l, err := checklock.AcquireFullLock(testStateDir(t), "", mode, nil)
	if err != nil {
		t.Fatal(err)
	}
	release = sync.OnceFunc(l.Release)
	t.Cleanup(release)
	return release
}

// waitForWaiters returns once n runs wait for the lock; a run that ends first
// did not wait.
func waitForWaiters(t *testing.T, n int, done <-chan briefRun) {
	t.Helper()
	testutil.WaitFor(t, 20*time.Second, "the run to wait for the check lock", func() bool {
		select {
		case r := <-done:
			t.Fatalf("the run did not wait: exit %d, out:\n%s", r.code, r.out)
		default:
		}
		return len(checklock.ReadWaiting(testStateDir(t))) == n
	})
}

func finish(t *testing.T, done <-chan briefRun) briefRun {
	t.Helper()
	select {
	case r := <-done:
		return r
	case <-time.After(60 * time.Second):
		t.Fatal("the run did not finish")
		return briefRun{}
	}
}

func passes(t *testing.T, done <-chan briefRun) {
	t.Helper()
	if r := finish(t, done); r.code != 0 {
		t.Errorf("exit = %d, out:\n%s", r.code, r.out)
	}
}

// Large: a heavy run could start next to two others or a full check, which needs the real lock and go tool.
func TestBrief_HeavyRunWaitsForTheCheckLock(t *testing.T) {
	t.Parallel()
	repo := testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, repo, "a_test.go", "package tiny\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n")
	testutil.CommitAll(t, repo, "module")

	for _, tc := range []struct {
		name    string
		holders []checklock.LockMode
		args    []string
	}{
		{"exclusive holder", []checklock.LockMode{checklock.LockExclusive}, []string{"go-test", "./..."}},
		{"two shared holders", []checklock.LockMode{checklock.LockShared, checklock.LockShared}, []string{"go-test", "./..."}},
		{"--base", []checklock.LockMode{checklock.LockExclusive}, []string{"go-test", "--base", "main", "./..."}},
		{"--against", []checklock.LockMode{checklock.LockExclusive}, []string{"go-test", "--against", "HEAD", "./..."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var releases []func()
			for _, mode := range tc.holders {
				releases = append(releases, holdCheckLock(t, mode))
			}
			done := startBrief(t, repo, tc.args...)
			waitForWaiters(t, 1, done)
			passes(t, startBrief(t, repo, "go-test", "-run", "TestA", "./..."))
			passes(t, startBrief(t, repo, "go-vet", "./..."))
			for _, release := range releases {
				release()
			}
			passes(t, done)
		})
	}
}

// Large: the wait could count as the run's own time, which needs a real run behind a held lock.
func TestBrief_HeavyRunWaitIsOutsideDurationAndHangLimit(t *testing.T) {
	t.Parallel()
	data := cmdtest.EnvValue(cmdtest.EnvFor(t), "XDG_DATA_HOME")
	cmdtest.SetEnvFor(t, brief.EnvCheckHang, "1s")
	mod := goModule(t)
	release := holdCheckLock(t, checklock.LockExclusive)

	done := startBrief(t, mod, "go-test", "./...")
	waitForWaiters(t, 1, done)
	// The wait has to be longer than the hang limit.
	<-time.After(1500 * time.Millisecond)
	released := time.Now()
	release()
	passes(t, done)

	after := time.Since(released)
	var e brief.IndexEntry
	if err := json.Unmarshal([]byte(indexLines(t, data)[0]), &e); err != nil {
		t.Fatal(err)
	}
	if d := time.Duration(e.DurationMS) * time.Millisecond; d > after {
		t.Errorf("duration %s is longer than the %s since the release: it counts the wait", d, after)
	}
}

// Large: repeats could share one hold or block each other, which needs real runs behind a held lock.
func TestBrief_HeavyRepeatTakesOneHoldPerRun(t *testing.T) {
	t.Parallel()
	mod, counter := countingModule(t)
	releaseA := holdCheckLock(t, checklock.LockShared)
	releaseB := holdCheckLock(t, checklock.LockShared)

	done := startBrief(t, mod, "go-test", "--repeat", "3", "--parallel", "3", "./...")
	waitForWaiters(t, 3, done)
	releaseA()
	passes(t, done)
	releaseB()
	if got := countLines(t, counter); got != 3 {
		t.Errorf("the test ran %d times, want 3", got)
	}
}

// Large: a run inside a heavy run could wait on its own parent forever, which needs the real lock.
func TestBrief_MarkedRunTakesNoHold(t *testing.T) {
	t.Parallel()
	mod := goModule(t)
	holdCheckLock(t, checklock.LockExclusive)

	for _, mark := range []string{brief.EnvCheckRun, brief.EnvHeavyRun} {
		cmdtest.SetEnvFor(t, mark, "1")
		passes(t, startBrief(t, mod, "go-test", "./..."))
		cmdtest.SetEnvFor(t, mark, "")
	}
	// Left waiting: the signal ends it, as nothing releases the lock.
	repo := testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, repo, "a_test.go", "package tiny\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n")
	testutil.CommitAll(t, repo, "module")
	signals := make(chan os.Signal, 1)
	var out bytes.Buffer
	d := Deps{
		Env:     cmdbase.Env{Stdout: &out, Stderr: &out, Getwd: func() (string, error) { return repo, nil }, Env: cmdtest.EnvFor(t)},
		Signals: func() (<-chan os.Signal, func()) { return signals, func() {} },
	}

	done := make(chan briefRun, 1)
	go func() {
		err := cmdtest.Run(t, d.Env, []string{"brief", "go-test", "--base", "main", "./..."}, New(d))
		code := 0
		if ee, ok := errors.AsType[*cmdbase.ExitError](err); ok {
			code = ee.Code
		}
		done <- briefRun{out.String(), code}
	}()
	waitForWaiters(t, 1, done)
	signals <- syscall.SIGINT
	if r := finish(t, done); r.code != 2 || !strings.Contains(r.out, "brief: interrupted") {
		t.Errorf("exit = %d, out:\n%s", r.code, r.out)
	}
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// Large: an interrupt could leave a waiting file, a lock or a checkout behind, which needs the real lock and git.
func TestBrief_InterruptEndsAWaitingBaseRun(t *testing.T) {
	t.Parallel()
	repo := testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, repo, "a_test.go", "package tiny\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n")
	testutil.CommitAll(t, repo, "module")
	root, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	const line, cleared = "check: waiting for the check lock held by another run", "\r\x1b[K"

	for _, tc := range []struct {
		name    string
		waiters int
		args    []string
	}{
		{"--base", 1, []string{"--base", "main"}},
		{"--against", 1, []string{"--against", "HEAD"}},
		{"--repeat", 3, []string{"--base", "main", "--repeat", "3", "--parallel", "3"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			release := holdCheckLock(t, checklock.LockExclusive)
			signals := make(chan os.Signal, 1)
			var out bytes.Buffer
			var errOut lockedBuffer
			d := Deps{
				Env:     cmdbase.Env{Stdout: &out, Stderr: &errOut, Getwd: func() (string, error) { return repo, nil }, Env: cmdtest.EnvFor(t)},
				Signals: func() (<-chan os.Signal, func()) { return signals, func() {} },
			}
			done := make(chan briefRun, 1)
			go func() {
				args := append(append([]string{"brief", "go-test"}, tc.args...), "./...")
				err := cmdtest.Run(t, d.Env, args, New(d))
				code := 0
				if ee, ok := errors.AsType[*cmdbase.ExitError](err); ok {
					code = ee.Code
				}
				done <- briefRun{out.String(), code}
			}()
			waitForWaiters(t, tc.waiters, done)

			// One line, however many runs of this command wait.
			testutil.WaitFor(t, 20*time.Second, "the waiting line", func() bool { return errOut.String() != "" })
			if got := errOut.String(); got != line {
				t.Errorf("stderr while waiting = %q, want %q", got, line)
			}
			for _, w := range checklock.ReadWaiting(testStateDir(t)) {
				if w.Root != root || w.HeldBy != "" {
					t.Errorf("waiting file = %+v, want root %s and no holder", w, root)
				}
			}

			signals <- syscall.SIGINT
			if r := finish(t, done); r.code != 2 || !strings.Contains(r.out, "interrupted") {
				t.Errorf("exit = %d, out:\n%s", r.code, r.out)
			}
			if w := checklock.ReadWaiting(testStateDir(t)); len(w) != 0 {
				t.Fatalf("waiting files left: %+v", w)
			}
			if got := errOut.String(); got != line+cleared {
				t.Errorf("stderr = %q, want the line cleared", got)
			}
			assertOnlyOwnWorktree(t, repo)

			release()
			free := make(chan struct{})
			go func() {
				defer close(free)
				holdCheckLock(t, checklock.LockExclusive)()
			}()
			select {
			case <-free:
			case <-time.After(20 * time.Second):
				t.Fatal("the interrupted run still holds the lock")
			}
		})
	}
}

// Large: the mark could miss the test process, which needs a real one.
func TestBrief_HeavyRunMarksItsChildren(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	testutil.WriteFile(t, dir, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, dir, "a_test.go", "package tiny\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\n"+
		"func TestMark(t *testing.T) { os.WriteFile(\"mark\", []byte(os.Getenv(\"GX_HEAVY_RUN\")), 0o600) }\n")

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"go-test", "-count=1", "./..."}, "1"},
		{[]string{"go-test", "-count=1", "-run", "TestMark", "./..."}, ""},
	} {
		passes(t, startBrief(t, dir, tc.args...))
		got, err := os.ReadFile(filepath.Join(dir, "mark"))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != tc.want {
			t.Errorf("%v: mark = %q, want %q", tc.args, got, tc.want)
		}
	}
}

func TestBrief_HeavyRunStopsOnALockFileItCannotOpen(t *testing.T) {
	t.Parallel()
	mod := goModule(t)
	stateDir := testStateDir(t)
	if err := checklock.EnsureFullLockFiles(stateDir); err != nil {
		t.Fatal(err)
	}
	// A link to itself cannot be opened, whoever runs the test.
	intent := filepath.Join(stateDir, "check-full.intent.lock")
	if err := os.Remove(intent); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(intent, intent); err != nil {
		t.Fatal(err)
	}

	out, code := runBriefCmd(t, mod, "go-test", "./...")
	if code != 2 || !strings.Contains(out, "check-full.intent.lock: too many levels of symbolic links") {
		t.Errorf("exit = %d, out:\n%s", code, out)
	}
}
