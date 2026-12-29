package testutil

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"testing"
)

// StartWrappedSleeper starts a sleeper behind a parent that, like `go run`,
// only waits for it: the parent ends when the child does. The caller owns
// parent.Wait.
func StartWrappedSleeper(t *testing.T) (parent *exec.Cmd, childPID int) {
	t.Helper()
	cmd := exec.Command("/bin/sh", "-c", "/bin/sleep 300 & echo $!; wait")
	cmd.Env = []string{}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
	if _, err := fmt.Fscan(out, &childPID); err != nil {
		t.Fatal(err)
	}
	return cmd, childPID
}

// StartSleeper starts a process that runs until killed and returns its pid and a
// channel closed once it has ended. A non-empty arg shows in its command line.
// The process inherits held, and so any flock on it.
func StartSleeper(t *testing.T, held *os.File, arg string) (pid int, ended <-chan struct{}) {
	t.Helper()
	cmd := exec.Command("/bin/sleep", "300")
	if arg != "" {
		// The second command stops sh from exec-ing sleep, which would drop arg.
		cmd = exec.Command("/bin/sh", "-c", "/bin/sleep 300; :", arg)
	}
	cmd.Env = []string{}
	if held != nil {
		cmd.ExtraFiles = []*os.File{held}
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	t.Cleanup(func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
	})
	return cmd.Process.Pid, done
}
