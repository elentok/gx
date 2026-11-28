package procgroup_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/server/procgroup"
	"github.com/elentok/gx/testutil"
)

// start runs cmd in its own group and kills whatever is left of it afterwards.
func start(t *testing.T, cmd *exec.Cmd) (pgid int) {
	t.Helper()
	procgroup.Configure(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pgid = cmd.Process.Pid
	t.Cleanup(func() { _ = syscall.Kill(-pgid, syscall.SIGKILL) })
	return pgid
}

func gone(pid int) bool { return syscall.Kill(pid, 0) == syscall.ESRCH }

func TestStop_KillsChildOfExitedLeaderThatIgnoresSigterm(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command("sh", "-c", `(trap '' TERM; : > ready; exec sleep 30) & echo $! > pid`)
	cmd.Dir = dir
	pgid := start(t, cmd)
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	testutil.WaitFor(t, 5*time.Second, "child to ignore SIGTERM", func() bool {
		_, err := os.Stat(filepath.Join(dir, "ready"))
		return err == nil
	})
	raw, err := os.ReadFile(filepath.Join(dir, "pid"))
	if err != nil {
		t.Fatal(err)
	}
	child, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}

	procgroup.Stop(pgid, 100*time.Millisecond)

	testutil.WaitFor(t, 5*time.Second, "child to be gone", func() bool { return gone(child) })
}

func TestStop_ReturnsBeforeGraceWhenGroupObeysSigterm(t *testing.T) {
	cmd := exec.Command("sleep", "30")
	pgid := start(t, cmd)
	// The stop sees an empty group only once the leader has been reaped.
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	grace := 10 * time.Second

	began := time.Now()
	procgroup.Stop(pgid, grace)

	if took := time.Since(began); took >= grace/2 {
		t.Fatalf("Stop took %s, want well under the %s grace", took, grace)
	}
	<-waited
	if !gone(-pgid) {
		t.Fatal("group still has a member")
	}
}

func TestStop_ReturnsAtOnceForEmptyGroup(t *testing.T) {
	cmd := exec.Command("true")
	pgid := start(t, cmd)
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	grace := 10 * time.Second

	began := time.Now()
	procgroup.Stop(pgid, grace)

	if took := time.Since(began); took >= grace/2 {
		t.Fatalf("Stop took %s on an empty group", took)
	}
}
