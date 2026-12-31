package mockreviewrun_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/selfbuild"
	"github.com/elentok/gx/server/mockreview"
	"github.com/elentok/gx/server/mockreview/mockreviewrun"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockrun"
)

// writeResult is the end of a fake build's script: it answers in the result
// file, the last argument.
const writeResult = `for last; do :; done
printf '%s' "$RESULT" > "$last"
echo stray output
`

type branchRig struct {
	check     mockreviewrun.Branch
	dir       string
	log       bytes.Buffer
	inProcess int
}

// newBranchRig is a Branch whose build writes script in place of gx, in a gx
// checkout.
func newBranchRig(t *testing.T, script string) *branchRig {
	t.Helper()
	r := &branchRig{dir: t.TempDir()}
	testutil.WriteFile(t, r.dir, "go.mod", "module "+selfbuild.Module+"\n")
	if err := os.Mkdir(filepath.Join(r.dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.check = mockreviewrun.Branch{
		Delegation: &selfbuild.Delegation{
			Executable: "/usr/local/bin/gx",
			Build: func(_, out string) error {
				return os.WriteFile(out, []byte("#!/bin/sh\n"+script), 0o755)
			},
		},
		StateDir: t.TempDir(),
		Log:      slog.New(slog.NewTextHandler(&r.log, nil)),
		InProcess: func(context.Context, tickets.Epic, mockcapture.Browser, io.Writer, mockrun.Deps) mockreview.Result {
			r.inProcess++
			return mockreview.Result{Outcome: mockreview.NeedsReview}
		},
	}
	return r
}

func (r *branchRig) run(ctx context.Context, env ...string) mockreview.Result {
	browser := mockcapture.Browser{Dir: r.dir, Env: append([]string{"PATH=/usr/bin:/bin"}, env...)}
	return r.check.Check(ctx, tickets.Epic{Path: "/store/proj/epic"}, browser, io.Discard, mockrun.Deps{})
}

func TestBranch_UsesTheBuildsOutcome(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, result string
		want         mockreview.Result
		cause        string
	}{
		{name: "clean", result: `{"outcome":"clean"}`, want: mockreview.Result{Outcome: mockreview.Clean}},
		{name: "open", result: `{"outcome":"needs review","open":true}`,
			want: mockreview.Result{Outcome: mockreview.NeedsReview, Open: true}},
		{name: "cannot run", result: `{"outcome":"cannot run","cause":"no chromium"}`,
			want: mockreview.Result{Outcome: mockreview.CannotRun}, cause: "no chromium"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rig := newBranchRig(t, writeResult+"exit 1\n")

			got := rig.run(context.Background(), "RESULT="+tc.result)

			cause := ""
			if got.Cause != nil {
				cause, got.Cause = got.Cause.Error(), nil
			}
			if got != tc.want || cause != tc.cause || rig.inProcess != 0 {
				t.Errorf("result = %+v, cause %q, in-process runs %d, log %s", got, cause, rig.inProcess, &rig.log)
			}
		})
	}
}

func TestBranch_RunsTheBuildInTheWorktreeWithTheLaunchEnv(t *testing.T) {
	t.Parallel()
	seen := filepath.Join(t.TempDir(), "seen")
	rig := newBranchRig(t, `{ echo "$*"; pwd -P; echo "$PROJECT_VAR"; } > "$SEEN"`+"\n"+writeResult)

	rig.run(context.Background(), "SEEN="+seen, "PROJECT_VAR=set", `RESULT={"outcome":"clean"}`)

	dir, err := filepath.EvalSymlinks(rig.dir)
	if err != nil {
		t.Fatal(err)
	}
	saw, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(saw), "\n")
	wantArgs := "mock review-check /store/proj/epic " + rig.dir + " "
	if len(lines) < 3 || !strings.HasPrefix(lines[0], wantArgs) || lines[1] != dir || lines[2] != "set" {
		t.Errorf("the build saw %q, want args %q, cwd %q and the project variable", lines, wantArgs, dir)
	}
}

func TestBranch_FallsBackWithAWarning(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, script string
		build        selfbuild.Build
		want         string
	}{
		{name: "build fails", build: func(string, string) error { return errors.New("x.go:1: boom") }, want: "boom"},
		{name: "older gx without the subcommand", script: "echo 'unknown command' >&2\nexit 1\n", want: "unknown command"},
		{name: "older gx that prints help", script: "echo help\n", want: "no result"},
		{name: "unknown outcome", script: writeResult, want: "maybe"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rig := newBranchRig(t, tc.script)
			if tc.build != nil {
				rig.check.Delegation.Build = tc.build
			}

			got := rig.run(context.Background(), `RESULT={"outcome":"maybe"}`)

			if got.Outcome != mockreview.NeedsReview || rig.inProcess != 1 {
				t.Errorf("result = %+v after %d in-process runs, want the in-process one", got, rig.inProcess)
			}
			if log := rig.log.String(); !strings.Contains(log, "level=WARN") || !strings.Contains(log, tc.want) {
				t.Errorf("log = %q, want a warning holding %q", log, tc.want)
			}
		})
	}
}

func TestBranch_OutsideAGxCheckoutRunsInProcessSilently(t *testing.T) {
	t.Parallel()
	rig := newBranchRig(t, "")
	rig.dir = t.TempDir()
	rig.check.Delegation.Build = func(string, string) error {
		t.Error("built outside a gx checkout")
		return nil
	}

	rig.run(context.Background())

	if rig.inProcess != 1 || rig.log.Len() != 0 {
		t.Errorf("in-process runs = %d, log = %q", rig.inProcess, &rig.log)
	}
}

// The script's child holds the alive pipe, so its end says the whole process
// group is gone.
func TestBranch_AStopEndsTheBuildsProcessGroup(t *testing.T) {
	t.Parallel()
	fifos := t.TempDir()
	alive, block := filepath.Join(fifos, "alive"), filepath.Join(fifos, "block")
	for _, path := range []string{alive, block} {
		if err := syscall.Mkfifo(path, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The inner shell says ready, so both processes are up before the signal.
	rig := newBranchRig(t, `exec 3>"$ALIVE"; /bin/sh -c 'echo ready >&3; exec /bin/cat "$BLOCK"'`+"\n")
	// Lets a cat that outlived a failed test go.
	t.Cleanup(func() {
		if f, err := os.OpenFile(block, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			f.Close()
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan mockreview.Result, 1)
	go func() { done <- rig.run(ctx, "ALIVE="+alive, "BLOCK="+block) }()

	ended := make(chan error, 1)
	go func() {
		f, err := os.Open(alive)
		if err != nil {
			ended <- err
			return
		}
		defer f.Close()
		if _, err := f.Read(make([]byte, 16)); err != nil {
			ended <- err
			return
		}
		cancel()
		_, err = io.ReadAll(f)
		ended <- err
	}()

	select {
	case err := <-ended:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("timed out waiting for the process group to end")
	}
	got := <-done
	if got.Outcome != mockreview.CannotRun || !errors.Is(got.Cause, context.Canceled) || rig.inProcess != 0 {
		t.Errorf("result = %+v after %d in-process runs, want the stop only", got, rig.inProcess)
	}
}
