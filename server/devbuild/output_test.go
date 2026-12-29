package devbuild_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/server/devbuild"
	"github.com/elentok/gx/server/devvite/vitetest"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

// touch is the body line that tells the test make got this far.
const touch = `: > "$ctl/printed"`

// awaitFile waits for a file the fake make writes into its ctl folder.
func (f fakeMake) awaitFile(t *testing.T, name string) {
	t.Helper()
	testutil.WaitFor(t, waitLimit, "make to write "+name, func() bool {
		_, err := os.Stat(filepath.Join(f.ctl, name))
		return err == nil
	})
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestOutput_ReadIsCleanedAndTheLogIsRaw(t *testing.T) {
	t.Parallel()
	fake := newFakeMake(t, `printf '\033[31mred\033[0m\n'
printf 'first\rsecond\rlast\n' >&2
printf 'crlf\r\n'
printf 'load 10%%\rload \033[1m50%%\033[0m\r'
`+touch+"\n"+holdUntilReleased)
	h := startServer(t, fake, vitetest.WriteDevCheckout(t, true))
	startBuild(t, h)
	fake.awaitFile(t, "printed")

	// The unfinished line shows while make still runs.
	want := []string{"red", "last", "crlf", "load 50%"}
	servertest.WaitFor(t, waitLimit, "the cleaned output", func() bool {
		return slices.Equal(readBuild(t, h).Output, want)
	})
	if st := readBuild(t, h); st.State != ops.DevBuildStateRunning || st.LogPath == "" {
		t.Errorf("read = %+v, want running with a log path", st)
	}

	fake.release(t)
	done := awaitEnd(t, h)
	if !slices.Equal(done.Output, want) {
		t.Errorf("output after the end = %q, want %q", done.Output, want)
	}
	raw := "\x1b[31mred\x1b[0m\nfirst\rsecond\rlast\ncrlf\r\nload 10%\rload \x1b[1m50%\x1b[0m\r"
	if got := readFile(t, done.LogPath); got != raw {
		t.Errorf("log file = %q, want %q", got, raw)
	}
}

func TestOutput_LogFileHoldsAllAndTheReadTheLastLines(t *testing.T) {
	t.Parallel()
	const lines, kept = 600, 500
	fake := newFakeMake(t, `i=1; while [ $i -le `+strconv.Itoa(lines)+` ]; do echo "line $i"; i=$((i+1)); done`)
	h := startServer(t, fake, vitetest.WriteDevCheckout(t, true))
	startBuild(t, h)
	first := awaitEnd(t, h)

	if n := len(first.Output); n != kept {
		t.Fatalf("read has %d lines, want %d", n, kept)
	}
	if got, want := first.Output[0], "line "+strconv.Itoa(lines-kept+1); got != want {
		t.Errorf("first read line = %q, want %q", got, want)
	}
	if got, want := first.Output[kept-1], "line "+strconv.Itoa(lines); got != want {
		t.Errorf("last read line = %q, want %q", got, want)
	}
	dir := filepath.Join(h.StateDir, "logs", "build")
	if filepath.Dir(first.LogPath) != dir {
		t.Errorf("log path = %q, want a file in %q", first.LogPath, dir)
	}
	if n := strings.Count(readFile(t, first.LogPath), "\n"); n != lines {
		t.Errorf("log file has %d lines, want %d", n, lines)
	}
	for path, want := range map[string]os.FileMode{dir: 0o700, first.LogPath: 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s mode = %o, want %o", path, got, want)
		}
	}

	startBuild(t, h)
	second := awaitEnd(t, h)
	if second.LogPath == first.LogPath {
		t.Errorf("second build reused the log file %q", first.LogPath)
	}
	for _, path := range []string{first.LogPath, second.LogPath} {
		if _, err := os.Stat(path); err != nil {
			t.Error(err)
		}
	}
}

func TestOutput_EventArrivesWhileMakeRuns(t *testing.T) {
	t.Parallel()
	fake := newFakeMake(t, `while [ -d "$ctl" ] && [ ! -e "$ctl/print" ]; do sleep 0.01; done
echo compiling
`+holdUntilReleased)
	h := startServer(t, fake, vitetest.WriteDevCheckout(t, true))
	ctx, cancel := context.WithTimeout(context.Background(), 2*waitLimit)
	defer cancel()
	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	evs, err := h.Client.Events(ctx, snap.Seq)
	if err != nil {
		t.Fatal(err)
	}
	startBuild(t, h)
	defer awaitEnd(t, h)
	defer fake.release(t)
	// The start's own event: the next one can only be for output.
	servertest.WaitForEvent(ctx, t, evs, ops.EventDevBuildChanged, "")

	if err := os.WriteFile(filepath.Join(fake.ctl, "print"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	servertest.WaitForEvent(ctx, t, evs, ops.EventDevBuildChanged, "")

	servertest.WaitFor(t, waitLimit, "the printed line", func() bool {
		st := readBuild(t, h)
		return st.State == ops.DevBuildStateRunning && slices.Equal(st.Output, []string{"compiling"})
	})
}

// Large: a fast burst could flood the observer or lose its last line, which needs a real make printing over time.
func TestOutput_BurstIsRateLimitedAndItsEndAnnounced(t *testing.T) {
	t.Parallel()
	const lines = 200
	fake := newFakeMake(t, `i=1; while [ $i -le `+strconv.Itoa(lines)+` ]; do echo "line $i"; i=$((i+1)); sleep 0.001; done
`+holdUntilReleased)
	var mu sync.Mutex
	var calls int
	announced := false
	var b *devbuild.Builder
	b = devbuild.New(devbuild.Config{
		Env:            fake.env(),
		RestartBinary:  restartsTarget,
		Checkout:       inDir(t.TempDir()),
		LogDir:         t.TempDir(),
		OutputInterval: 100 * time.Millisecond,
		Observer: func() {
			snap := b.Snapshot()
			mu.Lock()
			defer mu.Unlock()
			calls++
			if snap.State == devbuild.StateRunning && slices.Contains(snap.Output, "line "+strconv.Itoa(lines)) {
				announced = true
			}
		},
	})
	start(t, b)
	defer awaitResult(t, b)
	defer fake.release(t)

	testutil.WaitFor(t, waitLimit, "a call that reads the last line while make runs", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return announced
	})
	mu.Lock()
	defer mu.Unlock()
	if calls > lines/5 {
		t.Errorf("%d observer calls for %d lines, want far fewer", calls, lines)
	}
}

func TestOutput_UnwritableLogFolderFailsTheBuild(t *testing.T) {
	t.Parallel()
	fake := newFakeMake(t, "exit 0")
	h := startServer(t, fake, vitetest.WriteDevCheckout(t, true))
	logs := filepath.Join(h.StateDir, "logs")
	if err := os.MkdirAll(logs, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(logs, "build"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if res := startBuild(t, h); res.Refused {
		t.Fatalf("start = %+v, want accepted", res)
	}
	st := awaitEnd(t, h)

	if st.State != ops.DevBuildStateFailed || st.ExitCode != nil || !strings.Contains(st.Reason, "log file") || st.LogPath != "" {
		t.Errorf("read = %+v, want failed with a log file reason", st)
	}
	if _, err := os.Stat(filepath.Join(fake.ctl, "arg")); !os.IsNotExist(err) {
		t.Errorf("make ran (stat err %v)", err)
	}
}

// Large: a background child holding the output pipe could stall the result, which needs real processes and a pipe.
func TestOutput_ResultDoesNotWaitForAChildHoldingTheOutput(t *testing.T) {
	t.Parallel()
	fake := newFakeMake(t, `echo built; sleep 60 & echo $! > "$ctl/child"`)
	b := devbuild.New(devbuild.Config{Env: fake.env(), RestartBinary: restartsTarget, Checkout: inDir(t.TempDir()), LogDir: t.TempDir()})

	start(t, b)
	// The child outlives waitLimit, so a result in time did not wait for it.
	snap := awaitResult(t, b)

	if snap.State != devbuild.StateDone || snap.ExitCode == nil || *snap.ExitCode != 0 {
		t.Errorf("snapshot = %+v, want done with exit code 0", snap)
	}
	if !slices.Equal(snap.Output, []string{"built"}) {
		t.Errorf("output = %q, want built", snap.Output)
	}
}
