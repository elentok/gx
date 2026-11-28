// Package procgroup runs a child in its own process group and stops that whole
// group. It imports only the standard library.
package procgroup

import (
	"os/exec"
	"syscall"
	"time"
)

const pollInterval = 20 * time.Millisecond

// Configure puts the child in its own group, so a stop also reaches the
// processes it starts.
func Configure(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// Stop sends SIGTERM to the group, then SIGKILL if a member is left after
// grace. It returns once the group is empty or has been sent SIGKILL. The
// group's first process may have exited already, and need not be a child of the
// caller.
func Stop(pgid int, grace time.Duration) {
	// kill(0) and kill(-1) mean "my own group" and "every process".
	if pgid <= 1 || empty(pgid) {
		return
	}
	_ = syscall.Kill(-pgid, syscall.SIGTERM)
	deadline := time.NewTimer(grace)
	defer deadline.Stop()
	tick := time.NewTicker(pollInterval)
	defer tick.Stop()
	for !empty(pgid) {
		select {
		case <-tick.C:
		case <-deadline.C:
			// An empty group's ID may be reused, so it is never signalled.
			if !empty(pgid) {
				_ = syscall.Kill(-pgid, syscall.SIGKILL)
			}
			return
		}
	}
}

// empty reports that the group has no member. Every answer but ESRCH, an error
// included, counts as a member left.
func empty(pgid int) bool {
	return syscall.Kill(-pgid, 0) == syscall.ESRCH
}
