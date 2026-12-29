// Package detach is gxfixture's `start`: the caller's side, which returns once
// the fixture is ready, and the detached fixture's side.
package detach

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/elentok/gx/syshealth"
	"github.com/elentok/gx/testutil/gxfixture/fixturectl"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/stableroot"
)

// `start` runs the direct form as a child in its own session and returns once
// that child is ready. The child gets no pipe of the caller: its progress goes
// to an unlinked temp file which `start` copies to stderr, and its output to a
// pipe of `start`.

const (
	// detachedEnv marks the child: "<pid of start>:<pid of the owner, 0 if none>".
	detachedEnv = "GXFIXTURE_START"
	// stopLimitEnv shortens the child's shutdown limit, for tests.
	stopLimitEnv = "GXFIXTURE_STOP_LIMIT"
	// readyFD is the child's end of the output pipe, its first extra file.
	readyFD   = 3
	startPoll = 100 * time.Millisecond
)

// Child is the detached fixture's side of `start`.
type Child struct {
	// Starter is the pid of `start`.
	Starter, owner int
	stopLimit      time.Duration
	pipe           *os.File
	isReady        atomic.Bool
	// Root is set once claimed.
	Root atomic.Value
}

// FromEnv is nil in the direct form.
func FromEnv() *Child {
	starter, owner, ok := strings.Cut(os.Getenv(detachedEnv), ":")
	if !ok {
		return nil
	}
	// The server and its agents must not inherit it.
	_ = os.Unsetenv(detachedEnv)
	d := &Child{stopLimit: fixturectl.StopLimit, pipe: os.NewFile(readyFD, "ready")}
	d.Starter, _ = strconv.Atoi(starter)
	d.owner, _ = strconv.Atoi(owner)
	if limit, err := time.ParseDuration(os.Getenv(stopLimitEnv)); err == nil {
		d.stopLimit = limit
	}
	// Or a build or server child would keep the pipe open after we close it.
	syscall.CloseOnExec(readyFD)
	return d
}

// Getppid is the parent check's view: the real parent until the fixture is
// ready, then whether the owner still runs.
func (d *Child) Getppid() int {
	if !d.isReady.Load() {
		return os.Getppid()
	}
	if d.owner == 0 || syshealth.PidAlive(d.owner) {
		return d.Starter
	}
	return 0
}

// ForceEndAfterLimit ends a fixture whose shutdown a seeding step holds up.
func (d *Child) ForceEndAfterLimit() {
	if d.isReady.Load() {
		return
	}
	time.AfterFunc(d.stopLimit, func() {
		if root, ok := d.Root.Load().(string); ok {
			if err := (stableroot.Reaper{Session: os.Getpid()}).Remove(root); err != nil {
				fmt.Fprintln(os.Stderr, "gxfixture:", err)
			}
		}
		os.Exit(1)
	})
}

// Ready hands the fixture to its owner and sends res to `start`.
func (d *Child) Ready(res output.Output) error {
	if os.Getppid() != d.Starter {
		return errors.New("start ended before the fixture was ready")
	}
	// Before the send: `start` exits once it has read it.
	d.isReady.Store(true)
	defer d.pipe.Close()
	return json.NewEncoder(d.pipe).Encode(res)
}

// Start is `start`. args are those after the verb, and shellEnv is its --env.
func Start(shellEnv bool, args []string) error {
	// Read first: a parent that dies later changes it.
	parent := os.Getppid()
	owner, err := ownerPID(parent)
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	progress, childLog, err := unlinkedLog()
	if err != nil {
		return err
	}
	defer progress.Close()
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	defer r.Close()
	// A pipe the caller's shell left open on a higher descriptor would
	// otherwise live on in the fixture.
	for fd := readyFD; fd < 256; fd++ {
		syscall.CloseOnExec(fd)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	// So that a closed stderr does not kill us before the child is stopped.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)

	cmd := exec.Command(exe, args...)
	cmd.Env = append(os.Environ(), fmt.Sprintf("%s=%d:%d", detachedEnv, os.Getpid(), owner))
	cmd.Stdout, cmd.Stderr = childLog, childLog
	cmd.ExtraFiles = []*os.File{w}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	err = cmd.Start()
	_ = w.Close()
	_ = childLog.Close()
	if err != nil {
		return err
	}
	pid := cmd.Process.Pid

	read := make(chan []byte, 1)
	go func() {
		b, _ := io.ReadAll(r)
		read <- b
	}()
	tick := time.NewTicker(startPoll)
	defer tick.Stop()
	for {
		select {
		case b := <-read:
			_, _ = io.Copy(os.Stderr, progress)
			var res output.Output
			if json.Unmarshal(b, &res) != nil {
				// Reaped first: a zombie still counts as part of the session.
				_ = cmd.Wait()
				return errors.Join(errors.New("the fixture ended before it was ready"), fixturectl.StopStarted(pid, os.Stderr))
			}
			// Without the secrets: `open` signs in without them.
			if shellEnv {
				fmt.Print(res.ShellEnv())
			} else {
				public, err := res.PublicJSON()
				if err != nil {
					return err
				}
				if _, err := os.Stdout.Write(public); err != nil {
					return err
				}
			}
			fmt.Fprintf(os.Stderr, "gxfixture: stop it with `go run ./testutil/gxfixture stop %d`\n", res.PID)
			return nil
		case <-tick.C:
			_, _ = io.Copy(os.Stderr, progress)
			if os.Getppid() == parent {
				continue
			}
		case <-ctx.Done():
		}
		_ = cmd.Process.Signal(syscall.SIGTERM)
		waited := make(chan struct{})
		go func() {
			defer close(waited)
			_ = cmd.Wait()
		}()
		err := fixturectl.StopStarted(pid, os.Stderr)
		<-waited
		return errors.Join(errors.New("stopped before the fixture was ready"), err)
	}
}

// unlinkedLog is a file the child writes and we read, gone from disk already so
// that nothing is left however either of us ends.
func unlinkedLog() (read, write *os.File, err error) {
	dir, err := os.MkdirTemp("", "gxfixture-start")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "log")
	if write, err = os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err != nil {
		return nil, nil, err
	}
	if read, err = os.Open(path); err != nil {
		_ = write.Close()
		return nil, nil, err
	}
	return read, write, nil
}

// ownerPID is the nearest process from pid upwards that is an agent, or 0.
func ownerPID(pid int) (int, error) {
	procs := syshealth.DefaultProcess()
	table, err := procs.Read()
	if err != nil {
		return 0, fmt.Errorf("list processes: %w", err)
	}
	parents := map[int]int{}
	for _, p := range table.Processes {
		parents[p.PID] = p.PPID
	}
	// An unreadable row has no parent, so the walk ends there.
	for ; pid > 1; pid = parents[pid] {
		// Exact arguments: a `ps` line cannot tell where a path with a space ends.
		argv := procs.Argv(pid)
		if len(argv) > 0 && (filepath.Base(argv[0]) == "codex" || syshealth.IsClaude(syshealth.Process{Argv: argv})) {
			return pid, nil
		}
	}
	return 0, nil
}
