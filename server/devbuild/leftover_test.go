package devbuild_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/server/devbuild"
	"github.com/elentok/gx/server/devvite/vitetest"
	"github.com/elentok/gx/server/procgroup"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/syshealth"
	"github.com/elentok/gx/testutil"
)

// leftover is a fake build this test started in its own group, as a server that
// died would have left it.
type leftover struct {
	fake   fakeMake
	record devbuild.Record
	// exited closes once the leader has ended and is reaped; an unreaped one
	// would keep its group alive.
	exited <-chan struct{}
}

func startLeftover(t *testing.T) leftover {
	t.Helper()
	fake := newFakeMake(t, withChildren(""))
	cmd := exec.Command(filepath.Join(fake.bin, "make"), "install")
	cmd.Env = fake.env()
	procgroup.Configure(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-exited
	})
	fake.awaitReady(t)
	start, err := syshealth.ProcessStart(cmd.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	return leftover{fake: fake, record: devbuild.Record{PID: cmd.Process.Pid, Start: start}, exited: exited}
}

// alive fails the test for each named process of the fake build that is gone.
func (l leftover) alive(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		pid, err := strconv.Atoi(l.fake.record(t, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := syscall.Kill(pid, 0); err != nil {
			t.Errorf("%s was signalled: %v", name, err)
		}
	}
}

// nextLife starts a server, stops it, lets seed write into its state folder and
// starts it again. It returns once the second life answers.
func nextLife(t *testing.T, seed func(recordPath string)) *servertest.Harness {
	t.Helper()
	fake := newFakeMake(t, "exit 0")
	h := startServer(t, fake, vitetest.WriteDevCheckout(t, true), withGrace)
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	seed(devbuild.RecordPath(h.StateDir))
	h.Restart(t)
	return h
}

func writeRecord(t *testing.T, path string, r devbuild.Record) {
	t.Helper()
	if err := devbuild.WriteRecord(path, r); err != nil {
		t.Fatal(err)
	}
}

func assertIdleWithoutRecord(t *testing.T, h *servertest.Harness) {
	t.Helper()
	if st := readBuild(t, h); st.State != ops.DevBuildStateIdle {
		t.Errorf("read = %+v, want idle", st)
	}
	assertNoRecord(t, devbuild.RecordPath(h.StateDir))
}

func assertNoRecord(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("record %s: stat = %v, want it removed", path, err)
	}
}

// Large: a leftover build group from a dead server survives only as real processes, and the new server must stop it before it answers.
func TestLeftover_IsStoppedBeforeTheServerAnswers(t *testing.T) {
	t.Parallel()
	left := startLeftover(t)
	var seeded time.Time

	h := nextLife(t, func(path string) {
		writeRecord(t, path, left.record)
		seeded = time.Now()
	})
	assertIdleWithoutRecord(t, h)

	// The stubborn member lasts until the SIGKILL, so an answer before the grace
	// passed means the server served during the stop.
	if took := time.Since(seeded); took < testGrace {
		t.Errorf("the server answered %v after the start, want the stop to come first", took)
	}
	left.fake.awaitGone(t)
}

func TestLeftover_WrongStartTimeSignalsNothing(t *testing.T) {
	t.Parallel()
	left := startLeftover(t)
	wrong := left.record
	wrong.Start += 100

	h := nextLife(t, func(path string) { writeRecord(t, path, wrong) })

	assertIdleWithoutRecord(t, h)
	left.alive(t, "leader", "plain", "stubborn")
}

func TestLeftover_GoneLeaderSignalsNothing(t *testing.T) {
	t.Parallel()
	left := startLeftover(t)
	left.fake.release(t)
	select {
	case <-left.exited:
	case <-time.After(waitLimit):
		t.Fatal("the fake make did not exit")
	}

	h := nextLife(t, func(path string) { writeRecord(t, path, left.record) })

	assertIdleWithoutRecord(t, h)
	left.alive(t, "plain", "stubborn")
}

func TestLeftover_GarbledRecordDoesNotStopTheStart(t *testing.T) {
	t.Parallel()
	h := nextLife(t, func(path string) {
		if err := os.WriteFile(path, []byte(`{"pid":`), 0o600); err != nil {
			t.Fatal(err)
		}
	})

	assertIdleWithoutRecord(t, h)
}

func TestRecord_LastsAsLongAsMake(t *testing.T) {
	t.Parallel()
	fake := newFakeMake(t, `echo $$ > "$ctl/leader"; touch "$ctl/ready"; `+holdUntilReleased)
	path := filepath.Join(t.TempDir(), "record.json")
	b := devbuild.New(devbuild.Config{Env: fake.env(), RestartBinary: restartsTarget, Checkout: inDir(t.TempDir()), LogDir: t.TempDir(), RecordPath: path})

	start(t, b)
	fake.awaitReady(t)
	got, err := devbuild.ReadRecord(path)
	if err != nil {
		t.Fatalf("ReadRecord during the build: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(fake.record(t, "leader")))
	if err != nil {
		t.Fatal(err)
	}
	began, err := syshealth.ProcessStart(pid)
	if err != nil {
		t.Fatal(err)
	}
	if want := (devbuild.Record{PID: pid, Start: began}); got != want {
		t.Errorf("record = %+v, want %+v", got, want)
	}

	fake.release(t)
	awaitResult(t, b)
	assertNoRecord(t, path)
}

// Large: the pid record of a running build must be removed by a real server stop, or the next server would signal a stale group.
func TestRecord_IsGoneAfterAServerStopDuringABuild(t *testing.T) {
	t.Parallel()
	fake := newFakeMake(t, withChildren(""))
	h := startServer(t, fake, vitetest.WriteDevCheckout(t, true), withGrace)
	startBuild(t, h)
	fake.awaitReady(t)
	path := devbuild.RecordPath(h.StateDir)
	testutil.WaitFor(t, waitLimit, "the record of the running build", func() bool {
		_, err := devbuild.ReadRecord(path)
		return err == nil
	})

	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}

	assertNoRecord(t, path)
}
