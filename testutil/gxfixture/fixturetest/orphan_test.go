package fixturetest

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/syshealth"
	"github.com/elentok/gx/testutil"
)

// Nothing a fixture started may outlive it, however it ends.
func TestFixtureKill_LeavesNoOrphan(t *testing.T) {
	// The server and holders are the fixture's own: this test binary, which
	// started it, stays alive.
	t.Run("the fixture is SIGKILLed", func(t *testing.T) {
		r := StartWith(t, "restart-sessions", nil)
		t.Cleanup(func() { _ = os.RemoveAll(r.Root()) })
		pids, holders := fixtureProcesses(t, r)
		if holders == 0 {
			t.Fatal("the scenario has no agent holder to check")
		}
		t.Cleanup(func() {
			for _, pid := range pids {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		})

		if err := r.cmd.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		_ = r.cmd.Wait() // a zombie would still count as alive

		testutil.WaitFor(t, 10*time.Second, "the server and holders to exit after the fixture was killed", func() bool {
			for _, pid := range pids {
				if syshealth.PidAlive(pid) {
					return false
				}
			}
			return true
		})
	})

	// A child must not outlive Kill, even when the fixture itself is already gone.
	t.Run("Kill after the fixture is gone", func(t *testing.T) {
		dir := t.TempDir()
		pidFile := filepath.Join(dir, "child.pid")
		script := filepath.Join(dir, "fakefixture")
		body := "#!/bin/sh\nsleep 300 >/dev/null 2>&1 &\necho $! > " + pidFile + "\necho '{}'\nwait\n"
		if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		old := FixtureBin
		FixtureBin = script
		t.Cleanup(func() { FixtureBin = old })

		var kill func()
		r, err := launchProc(startTimeout, func(f func()) { kill = f }, "ignored", nil)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(pidFile)
		if err != nil {
			t.Fatal(err)
		}
		child, err := strconv.Atoi(strings.TrimSpace(string(raw)))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = syscall.Kill(child, syscall.SIGKILL) })

		// The leader dies without cleaning up, as when the fixture binary is killed.
		_ = r.cmd.Process.Signal(syscall.SIGKILL)
		kill()

		testutil.WaitFor(t, 10*time.Second, "the fixture's child to exit after Kill", func() bool { return !syshealth.PidAlive(child) })
	})
}

// fixtureProcesses is the server, the agent holders of the saved sessions and
// everything under them. A detached holder is no descendant of the fixture, so
// its session id finds it.
func fixtureProcesses(t *testing.T, r *Running) (pids []int, holders int) {
	t.Helper()
	sessions := r.Sessions(t)
	children := map[int][]int{}
	rows := testutil.PsRows(t, r.Env)
	for _, row := range rows {
		children[row.PPID] = append(children[row.PPID], row.PID)
	}
	pids = slices.Clone(children[r.cmd.Process.Pid])
	// The holder's command line names its session.
	for _, row := range rows {
		if strings.Contains(row.Command, "agent-holder") &&
			slices.ContainsFunc(sessions, func(s wire.SessionInfo) bool { return strings.Contains(row.Command, s.ID) }) {
			holders++
			pids = append(pids, row.PID)
		}
	}
	for i := 0; i < len(pids); i++ {
		pids = append(pids, children[pids[i]]...)
	}
	return pids, holders
}
