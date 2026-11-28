package devvite

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/testutil"
)

func TestExecProcessStop_KillsChildLeftByExitedPnpm(t *testing.T) {
	dir := t.TempDir()
	// A fake pnpm that obeys SIGTERM at once and leaves a child that ignores it.
	script := `(trap '' TERM; : > ready; exec sleep 30) &
echo $! > pid
trap 'exit 0' TERM
wait`
	cmd := exec.Command("sh", "-c", script)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
	proc := newExecProcess(cmd)
	proc.grace = 200 * time.Millisecond
	var child int
	testutil.WaitFor(t, 5*time.Second, "fake pnpm to be ready", func() bool {
		if _, err := os.Stat(filepath.Join(dir, "ready")); err != nil {
			return false
		}
		raw, _ := os.ReadFile(filepath.Join(dir, "pid"))
		pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
		child = pid
		return err == nil && strings.HasSuffix(string(raw), "\n")
	})

	proc.Stop()

	// Stop has returned, so the group is already empty or has been sent SIGKILL;
	// only the delivery and the reaping may still be in flight.
	testutil.WaitFor(t, time.Second, "child to be gone", func() bool {
		return syscall.Kill(child, 0) == syscall.ESRCH
	})
}
