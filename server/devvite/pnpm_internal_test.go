package devvite

import (
	"io"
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

func TestInstall_LeavesNoChildBehind(t *testing.T) {
	cases := map[string]struct {
		exit     string
		redirect string
		wantErr  bool
	}{
		"success":                     {"0", ">/dev/null 2>&1", false},
		"failure":                     {"1", ">/dev/null 2>&1", true},
		"success, child holds output": {"0", "", false},
		"failure, child holds output": {"1", "", true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			script := "#!/bin/sh\nsleep 30 " + tc.redirect + " &\necho $! > pid\nexit " + tc.exit + "\n"
			if err := os.WriteFile(filepath.Join(dir, "pnpm"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			// The command is looked up on the process PATH, not the child's.
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			childPid := func() int {
				raw, _ := os.ReadFile(filepath.Join(dir, "pid"))
				pid, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
				return pid
			}
			t.Cleanup(func() {
				if pid := childPid(); pid > 0 {
					_ = syscall.Kill(pid, syscall.SIGKILL)
				}
			})
			l := NewPnpmLauncher(os.Environ()).(*pnpmLauncher)
			l.outputDelay = 50 * time.Millisecond

			done := make(chan error, 1)
			go func() { done <- l.Install(t.Context(), dir, io.Discard) }()
			select {
			case err := <-done:
				if (err != nil) != tc.wantErr {
					t.Fatalf("Install error = %v, want error: %v", err, tc.wantErr)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("Install did not return while a child held its output")
			}

			child := childPid()
			if child <= 0 {
				t.Fatal("the fake pnpm recorded no child")
			}
			testutil.WaitFor(t, time.Second, "child to be gone", func() bool {
				return syscall.Kill(child, 0) == syscall.ESRCH
			})
		})
	}
}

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
