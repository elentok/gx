package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
	"github.com/elentok/gx/testutil/gxfixture/spec/standalone"
)

func (r *running) sessions(t *testing.T) []wire.SessionInfo {
	t.Helper()
	var list []wire.SessionInfo
	if err := json.Unmarshal([]byte(r.Gx(t, "agents", "list", "--json")), &list); err != nil {
		t.Fatal(err)
	}
	return list
}

func (r *running) wantAllCrashed(t *testing.T, n int) []wire.SessionInfo {
	t.Helper()
	var list []wire.SessionInfo
	var holders, agents int
	began := time.Now()
	// The server marks the dead sessions and reaps their processes after it
	// starts, so a one-shot read can see the state half way.
	settled := testutil.Poll(15*time.Second, 100*time.Millisecond, func() bool {
		list = r.sessions(t)
		if len(list) != n {
			return false
		}
		for _, s := range list {
			if s.Status.State != wire.SessionExited || s.Exit != wire.SessionExitCrashed {
				return false
			}
		}
		holders, agents = r.ProcessCounts(t)
		return holders == 0 && agents == 0
	})
	t.Logf("settle poll took %s (settled = %t)", time.Since(began).Round(time.Millisecond), settled)
	if !settled {
		t.Fatalf("sessions never settled to %d exited/crashed with no processes: holders = %d, agents = %d, list = %+v", n, holders, agents, list)
	}
	return list
}

// childProcess is a started command whose stdout and stderr go to a file, which
// is safe to read while it runs.
type childProcess struct {
	cmd    *exec.Cmd
	log    string
	exited chan struct{} // closed once the process is reaped
}

func startChild(t *testing.T, cmd *exec.Cmd) *childProcess {
	t.Helper()
	p := &childProcess{cmd: cmd, log: filepath.Join(t.TempDir(), "output.log"), exited: make(chan struct{})}
	out, err := os.Create(p.log)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// Reaped as soon as it exits: `server stop` waits on the pid, which a
	// zombie keeps alive until the 45 s stop timeout.
	go func() { _ = cmd.Wait(); close(p.exited) }()
	return p
}

func (p *childProcess) output() string {
	out, err := os.ReadFile(p.log)
	if err != nil {
		return err.Error()
	}
	return string(out)
}

// waitAnswer polls answers until it holds. It fails as soon as the process
// exits, and its error carries the process output.
func (p *childProcess) waitAnswer(timeout time.Duration, answers func() bool) error {
	exited := false
	held := testutil.Poll(timeout, 10*time.Millisecond, func() bool {
		select {
		case <-p.exited:
			exited = true
			return true
		default:
			return answers()
		}
	})
	switch {
	case exited:
		return fmt.Errorf("exited before it answered: %s\noutput:\n%s", p.cmd.ProcessState, p.output())
	case !held:
		return fmt.Errorf("did not answer within %s\noutput:\n%s", timeout, p.output())
	}
	return nil
}

func TestRestartSessionsWait_FailsWhenTheProcessExits(t *testing.T) {
	p := startChild(t, exec.Command("sh", "-c", "echo to-stdout; echo to-stderr >&2; exit 3"))
	err := p.waitAnswer(30*time.Second, func() bool { return false })
	if err == nil {
		t.Fatal("no error for a process that exited")
	}
	for _, want := range []string{"exited before it answered", "exit status 3", "to-stdout", "to-stderr"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q: %v", want, err)
		}
	}
}

func TestRestartSessionsWait_TimeoutCarriesTheOutput(t *testing.T) {
	p := startChild(t, exec.Command("sh", "-c", "echo still-starting; exec sleep 60"))
	t.Cleanup(func() {
		_ = p.cmd.Process.Kill()
		<-p.exited
	})
	testutil.WaitFor(t, 10*time.Second, "the output", func() bool { return strings.Contains(p.output(), "still-starting") })
	err := p.waitAnswer(0, func() bool { return false })
	if err == nil {
		t.Fatal("no error for a process that never answered")
	}
	for _, want := range []string{"did not answer", "still-starting"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error lacks %q: %v", want, err)
		}
	}
}

// restartAfterKill stops the server, kills every session holder and agent, then
// starts a server again, and returns once it answers. The new server is stopped
// at cleanup; the fixture stops the holders it started.
func (r *running) restartAfterKill(t *testing.T) {
	t.Helper()
	var ids []string
	for _, s := range r.sessions(t) {
		ids = append(ids, s.ID)
	}
	r.Gx(t, "server", "stop")
	r.KillSessionProcesses(t, ids)
	cmd := exec.Command(fixturetest.GxBin, "server")
	// The fixture's server finds the fake claude through <root>/bin, which Env lacks.
	cmd.Env = append(slices.Clone(r.Env), "PATH="+filepath.Join(r.Root(), "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	server := startChild(t, cmd)
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("restarted server output:\n%s", server.output())
			t.Logf("server log:\n%s", r.Gx(t, "server", "logs"))
		}
		stop := exec.Command(fixturetest.GxBin, "server", "stop")
		stop.Env = r.Env
		_ = stop.Run()
		// `server stop` cannot reach a server that hung before it listened.
		_ = cmd.Process.Kill()
		<-server.exited
	})
	err := server.waitAnswer(30*time.Second, func() bool {
		probe := exec.Command(fixturetest.GxBin, "server", "status", "--json")
		probe.Env = r.Env
		out, err := probe.Output()
		var st struct {
			Running bool `json:"running"`
		}
		return err == nil && json.Unmarshal(out, &st) == nil && st.Running
	})
	if err != nil {
		t.Fatalf("the restarted server %v", err)
	}
}

// TestRestartSessions_OptInOffResumesNothing restarts over dead sessions with the opt-in off: nothing
// is launched, and the sessions stay Exited.
// Large: a wrongly resumed session shows only as a real holder or agent process after the restart.
func TestRestartSessions_OptInOffResumesNothing(t *testing.T) {
	r := start(t, "restart-sessions")
	r.restartAfterKill(t)
	// The sessions must be settled as Exited with no processes; a wrongly
	// resumed session would leave Exited or start a holder.
	r.wantAllCrashed(t, standalone.RestartSessionCount)
	if holders, agents := r.ProcessCounts(t); holders != 0 || agents != 0 {
		t.Errorf("holders = %d, agents = %d, want none with the opt-in off", holders, agents)
	}
}

// Large: a session resumed twice shows only as extra real holder and agent processes after a restart.
func TestRestartSessions_OptInResumesEachSessionOnce(t *testing.T) {
	r := startWith(t, "restart-sessions", nil, "--config", "agents.restore-sessions-on-start=true")
	wantHolders, wantAgents := r.ProcessCounts(t)
	if wantHolders != standalone.RestartSessionCount {
		t.Fatalf("holders = %d before the restart, want %d", wantHolders, standalone.RestartSessionCount)
	}
	if wantAgents == 0 {
		t.Fatal("no agents under the holders before the restart")
	}
	r.restartAfterKill(t)
	testutil.WaitFor(t, 30*time.Second, "every session to be resumed once", func() bool {
		holders, agents := r.ProcessCounts(t)
		return holders == wantHolders && agents == wantAgents
	})
	time.Sleep(time.Second)
	if holders, agents := r.ProcessCounts(t); holders != wantHolders || agents != wantAgents {
		t.Errorf("holders/agents = %d/%d, want %d/%d (a session resumed twice?)", holders, agents, wantHolders, wantAgents)
	}
}

// Large: a restart over many dead sessions could leave some not Exited; only a real server recovering them all shows it.
func TestDeadMany(t *testing.T) {
	began := time.Now()
	r := start(t, "dead-many")
	t.Logf("fixture start took %s", time.Since(began).Round(time.Millisecond))
	r.wantAllCrashed(t, standalone.DeadSessionCount)
}

// Large: a dead question session must keep its Unread; the unit restore test asserts the opposite case.
func TestDeadQuestion(t *testing.T) {
	r := start(t, "dead-question")
	s := r.wantAllCrashed(t, 1)[0]
	if !s.Unread.Unread {
		t.Error("the dead session lost its Unread")
	}
}

// Large: the Design flag must survive a crash and restart; no unit test covers it.
func TestDeadDesign(t *testing.T) {
	r := start(t, "dead-design")
	if s := r.wantAllCrashed(t, 1)[0]; !s.Design {
		t.Errorf("session %s is not a design session", s.ID)
	}
}
