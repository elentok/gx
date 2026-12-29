package serverctl

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/lifecycle"
)

const preflightLine = `{"level":"ERROR","msg":"agent-runner preflight failed","err":"claude is not on PATH"}` + "\n"

// noServer is a client and state dir that no server answers for.
func noServer(t *testing.T) (*apiclient.Client, string) {
	t.Helper()
	dirs := config.DirsFrom(cmdtest.TempEnv(t))
	c, err := cmdbase.ServerClient(dirs)
	if err != nil {
		t.Fatal(err)
	}
	stateDir, err := dirs.StateDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	return c, stateDir
}

func appendLog(t *testing.T, path, text string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

// exitingSpawn is a child that logs text and has already exited.
func exitingSpawn(t *testing.T, stateDir, text string) spawnFunc {
	return func() (<-chan struct{}, error) {
		appendLog(t, server.LogPath(stateDir), text)
		exited := make(chan struct{})
		close(exited)
		return exited, nil
	}
}

func TestServerStart_ChildExitFailsAtOnceWithTheLogCause(t *testing.T) {
	t.Parallel()
	c, stateDir := noServer(t)
	plan := startPlan{stateDir: stateDir, spawn: exitingSpawn(t, stateDir, preflightLine), timeout: 2 * time.Second}

	start := time.Now()
	err := runServerStart(context.Background(), c, io.Discard, plan)

	want := "server did not start, claude is not on PATH, see gx server logs"
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
	if took := time.Since(start); took >= plan.timeout {
		t.Errorf("start took %s, want it to stop when the child exits", took)
	}
}

func TestServerStart_OldLogErrorIsNotReported(t *testing.T) {
	t.Parallel()
	c, stateDir := noServer(t)
	appendLog(t, server.LogPath(stateDir), preflightLine)
	plan := startPlan{stateDir: stateDir, spawn: exitingSpawn(t, stateDir, ""), timeout: 2 * time.Second}

	err := runServerStart(context.Background(), c, io.Discard, plan)

	want := "server did not start, see gx server logs"
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}

// A second `gx server start` loses the lock and exits while the first one's
// server is still starting.
func TestServerStart_ChildExitWaitsWhileAnotherServerHoldsTheLock(t *testing.T) {
	t.Parallel()
	c, stateDir := noServer(t)
	lock, err := lifecycle.AcquireLock(filepath.Join(stateDir, lifecycle.LockFileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(lock.Release)
	plan := startPlan{stateDir: stateDir, spawn: exitingSpawn(t, stateDir, ""), timeout: 100 * time.Millisecond}

	err = runServerStart(context.Background(), c, io.Discard, plan)

	if want := "server did not answer within 100ms"; err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}

func TestServerStart_TimeoutWithoutAChild(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, logged, report, want string
	}{
		{name: "no new log text", want: "server did not answer within 100ms"},
		{name: "log cause", logged: preflightLine, want: "server did not answer within 100ms: claude is not on PATH, see gx server logs"},
		{
			name: "service report and log cause", logged: preflightLine, report: "/tmp/report",
			want: "server did not answer within 100ms (launchd state saved to /tmp/report): claude is not on PATH, see gx server logs",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c, stateDir := noServer(t)
			appendLog(t, server.LogPath(stateDir), "an earlier run\n")
			plan := startPlan{
				stateDir: stateDir,
				spawn: func() (<-chan struct{}, error) {
					appendLog(t, server.LogPath(stateDir), tc.logged)
					return nil, nil
				},
				diagnose: func() string { return tc.report },
				timeout:  100 * time.Millisecond,
			}

			err := runServerStart(context.Background(), c, io.Discard, plan)

			if err == nil || err.Error() != tc.want {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestServerStart_FailureCauseFromTheLog(t *testing.T) {
	t.Parallel()
	const old = `{"level":"ERROR","msg":"old failure"}` + "\n"
	for _, tc := range []struct {
		name, added, want string
	}{
		{name: "nothing new"},
		{name: "only blank lines", added: "\n  \n"},
		{name: "error beats later plain line", added: preflightLine + "Error: exit\n", want: "claude is not on PATH"},
		{name: "last error wins", added: preflightLine + `{"level":"ERROR","msg":"bind failed"}` + "\n", want: "bind failed"},
		{name: "no error line", added: `{"level":"INFO","msg":"starting"}` + "\npanic: boom\n\n", want: "panic: boom"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "server.log")
			appendLog(t, path, old+tc.added)

			if got := startFailureCause(path, int64(len(old))); got != tc.want {
				t.Errorf("cause = %q, want %q", got, tc.want)
			}
		})
	}
	// A rotation leaves a file shorter than the offset, all of it new.
	t.Run("rotated log", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "server.log")
		appendLog(t, path, preflightLine)

		if got, want := startFailureCause(path, 1<<20), "claude is not on PATH"; !strings.Contains(got, want) {
			t.Errorf("cause = %q, want %q", got, want)
		}
	})
}
