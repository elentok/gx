package scripts_test

import (
	"errors"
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

// scratchGx stands in for the gx binary: it logs its arguments and the dirs it
// was given, shows its socket, then runs until it is signalled.
const scratchGx = `#!/usr/bin/env bash
{
  echo "args=$*"
  echo "pid=$$"
  echo "HOME=$HOME"
  echo "XDG_STATE_HOME=$XDG_STATE_HOME"
  echo "XDG_DATA_HOME=$XDG_DATA_HOME"
  echo "CODEX_HOME=$CODEX_HOME"
  echo "GX_HOLDER_DIR=${GX_HOLDER_DIR-unset}"
  echo "claude=$(command -v claude)"
} >>"$SCRATCH_LOG"
mkdir -p "$XDG_STATE_HOME/gx"
: >"$XDG_STATE_HOME/gx/server.sock"
exec sleep 600
`

type scratchRig struct {
	realHome, realCodex, work, log string
	env                            []string
}

func newScratchRig(t *testing.T) scratchRig {
	t.Helper()
	bin := t.TempDir()
	r := scratchRig{
		realHome:  t.TempDir(),
		realCodex: t.TempDir(),
		work:      resolved(t, t.TempDir()),
		log:       filepath.Join(bin, "log"),
	}
	writeExe(t, filepath.Join(bin, "gx"), scratchGx)
	writeExe(t, filepath.Join(bin, "claude"), "#!/usr/bin/env bash\necho \"claude HOME=$HOME args=$*\"\n")
	writeFile(t, filepath.Join(r.realCodex, "auth.json"), `{"token":"stand-in"}`)
	writeFile(t, filepath.Join(r.realCodex, "config.toml"), "model = \"real\"\n")
	r.env = []string{
		"PATH=" + bin + ":/usr/bin:/bin",
		"HOME=" + r.realHome,
		"CODEX_HOME=" + r.realCodex,
		"GX_HOLDER_DIR=/nowhere",
		"SCRATCH_GX=" + filepath.Join(bin, "gx"),
		"SCRATCH_LOG=" + r.log,
	}
	return r
}

// run runs the script and returns its stdout, stderr and exit code.
func (r scratchRig) run(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	script, err := filepath.Abs("scratch-server.sh")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", append([]string{script}, args...)...)
	cmd.Dir = r.work
	cmd.Env = r.env
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr):
		return stdout.String(), stderr.String(), exitErr.ExitCode()
	case err != nil:
		t.Fatalf("scratch server script: %v\n%s", err, stderr.String())
	}
	return stdout.String(), stderr.String(), 0
}

// start starts a server under dir and stops it again when the test ends.
func (r scratchRig) start(t *testing.T, dir string) (string, string) {
	t.Helper()
	t.Cleanup(func() { r.run(t, "stop", dir) })
	stdout, stderr, code := r.run(t, "start", dir)
	if code != 0 {
		t.Fatalf("start = exit %d\n%s%s", code, stdout, stderr)
	}
	return stdout, stderr
}

func (r scratchRig) logged(t *testing.T, key string) []string {
	t.Helper()
	var values []string
	for line := range strings.SplitSeq(readFile(t, r.log), "\n") {
		if value, ok := strings.CutPrefix(line, key+"="); ok {
			values = append(values, value)
		}
	}
	if len(values) == 0 {
		t.Fatalf("the stand-in logged no %s:\n%s", key, readFile(t, r.log))
	}
	return values
}

func (r scratchRig) serverPID(t *testing.T) int {
	t.Helper()
	pid, err := strconv.Atoi(r.logged(t, "pid")[0])
	if err != nil {
		t.Fatal(err)
	}
	return pid
}

func resolved(t *testing.T, path string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return real
}

func writeExe(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }

// shortDir keeps the scratch server's socket path under the unix limit, which
// t.TempDir on macOS does not.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := testutil.ShortTempDir("sc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return resolved(t, dir)
}

func TestScratchServer_IsolatesTheServer(t *testing.T) {
	t.Parallel()
	r := newScratchRig(t)
	dir := filepath.Join(shortDir(t), "s")
	stdout, stderr := r.start(t, dir)

	for key, want := range map[string]string{
		"args":           "server",
		"HOME":           filepath.Join(dir, "home"),
		"XDG_STATE_HOME": filepath.Join(dir, "state"),
		"XDG_DATA_HOME":  filepath.Join(dir, "data"),
		"CODEX_HOME":     filepath.Join(dir, "codex"),
		"GX_HOLDER_DIR":  "unset",
		"claude":         filepath.Join(dir, "bin", "claude"),
	} {
		if got := r.logged(t, key); len(got) != 1 || got[0] != want {
			t.Errorf("server %s = %q, want %q", key, got, want)
		}
	}
	if strings.Contains(stderr, "socket path") {
		t.Errorf("short dir warned about the socket path: %s", stderr)
	}
	if link, err := os.Readlink(filepath.Join(dir, "home", ".claude")); err != nil || link != filepath.Join(r.realHome, ".claude") {
		t.Errorf("home/.claude links to %q, %v; want the real one", link, err)
	}
	if got := readFile(t, filepath.Join(dir, "codex", "auth.json")); got != `{"token":"stand-in"}` {
		t.Errorf("codex auth = %q, want a copy of the real one", got)
	}
	wantTrust := "[projects." + strconv.Quote(r.work) + "]\ntrust_level = \"trusted\"\n"
	if got := readFile(t, filepath.Join(dir, "codex", "config.toml")); got != wantTrust {
		t.Errorf("codex config = %q, want %q", got, wantTrust)
	}

	// The printed lines point a client shell at the scratch server, and its
	// claude runs with the real HOME.
	client := exec.Command("bash", "-c", stdout+"\n"+`echo "$HOME|$XDG_STATE_HOME|$XDG_DATA_HOME|$CODEX_HOME|$(command -v gx)"; claude --x`)
	client.Env = r.env
	out, err := client.CombinedOutput()
	want := strings.Join([]string{
		filepath.Join(dir, "home"), filepath.Join(dir, "state"), filepath.Join(dir, "data"),
		filepath.Join(dir, "codex"), filepath.Join(dir, "bin", "gx"),
	}, "|") + "\nclaude HOME=" + r.realHome + " args=--x\n"
	if err != nil || string(out) != want {
		t.Errorf("client shell = %q, %v; want %q", out, err, want)
	}
}

func TestScratchServer_StopEndsOnlyItsServer(t *testing.T) {
	t.Parallel()
	r := newScratchRig(t)
	dir := filepath.Join(shortDir(t), "s")
	bystander := exec.Command("sleep", "600")
	bystander.Env = r.env
	if err := bystander.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bystander.Process.Kill(); _ = bystander.Wait() })
	r.start(t, dir)
	pid := r.serverPID(t)
	if !alive(pid) {
		t.Fatalf("server %d is not running after start", pid)
	}

	for range 2 {
		if _, stderr, code := r.run(t, "stop", dir); code != 0 {
			t.Fatalf("stop = exit %d\n%s", code, stderr)
		}
	}
	if alive(pid) {
		t.Errorf("server %d still runs after stop", pid)
	}
	if !alive(bystander.Process.Pid) {
		t.Error("stop ended a process it did not start")
	}
	if _, err := os.Stat(filepath.Join(dir, "codex")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("codex dir after stop: %v, want it deleted", err)
	}
	if got := readFile(t, filepath.Join(r.realCodex, "config.toml")); got != "model = \"real\"\n" {
		t.Errorf("real codex config = %q, want it unchanged", got)
	}
	if got := r.logged(t, "args"); len(got) != 1 || got[0] != "server" {
		t.Errorf("gx calls = %q, want only the foreground server", got)
	}

	// A recorded pid that now belongs to another process is left alone.
	writeFile(t, filepath.Join(dir, "server.pid"), strconv.Itoa(bystander.Process.Pid)+"\nThu Jan  1 00:00:00 1970\n")
	if _, stderr, code := r.run(t, "stop", dir); code != 0 {
		t.Fatalf("stop with a reused pid = exit %d\n%s", code, stderr)
	}
	// A signalled child of this test stays a zombie, so ask for its exit status.
	var status syscall.WaitStatus
	if got, err := syscall.Wait4(bystander.Process.Pid, &status, syscall.WNOHANG, nil); err != nil || got != 0 {
		t.Errorf("bystander wait = %d, %v; want it still running", got, err)
	}
}

// failingPs puts a fake ps first on PATH. While the returned counter file holds
// a positive number, each call decrements it and fails with no output.
func (r *scratchRig) failingPs(t *testing.T, failures int) string {
	t.Helper()
	bin := t.TempDir()
	counter := filepath.Join(bin, "counter")
	writeFile(t, counter, strconv.Itoa(failures))
	writeExe(t, filepath.Join(bin, "ps"), `#!/bin/bash
n=$(cat "`+counter+`")
if [ "$n" -gt 0 ]; then
  echo $((n - 1)) >"`+counter+`"
  exit 1
fi
exec /bin/ps "$@"
`)
	for i, e := range r.env {
		if path, ok := strings.CutPrefix(e, "PATH="); ok {
			r.env[i] = "PATH=" + bin + ":" + path
		}
	}
	return counter
}

// waitDead polls briefly: a stopped server may linger until it is reaped.
func waitDead(pid int) bool {
	return testutil.Poll(5*time.Second, 50*time.Millisecond, func() bool { return !alive(pid) })
}

func TestScratchServer_StopSurvivesAFailingPs(t *testing.T) {
	t.Parallel()
	t.Run("ps fails during stop", func(t *testing.T) {
		t.Parallel()
		r := newScratchRig(t)
		counter := r.failingPs(t, 0)
		dir := filepath.Join(shortDir(t), "s")
		r.start(t, dir)
		pid := r.serverPID(t)

		writeFile(t, counter, "2")
		if _, stderr, code := r.run(t, "stop", dir); code != 0 {
			t.Fatalf("stop = exit %d\n%s", code, stderr)
		}
		if !waitDead(pid) {
			t.Errorf("server %d still runs after stop", pid)
		}
	})
	t.Run("ps fails during start", func(t *testing.T) {
		t.Parallel()
		r := newScratchRig(t)
		r.failingPs(t, 1)
		dir := filepath.Join(shortDir(t), "s")
		r.start(t, dir)
		pid := r.serverPID(t)

		lines := strings.Split(readFile(t, filepath.Join(dir, "server.pid")), "\n")
		if len(lines) < 2 || lines[1] == "" {
			t.Errorf("server.pid = %q, want a recorded start time", lines)
		}
		if _, stderr, code := r.run(t, "stop", dir); code != 0 {
			t.Fatalf("stop = exit %d\n%s", code, stderr)
		}
		if !waitDead(pid) {
			t.Errorf("server %d still runs after stop", pid)
		}
	})
}

func TestScratchServer_Refusals(t *testing.T) {
	t.Parallel()
	r := newScratchRig(t)
	full := t.TempDir()
	writeFile(t, filepath.Join(full, "codex", "keep"), "x")

	if _, stderr, code := r.run(t, "start", full); code == 0 || !strings.Contains(stderr, "not empty") {
		t.Errorf("start in a full dir = exit %d, %q; want a refusal", code, stderr)
	}
	if _, stderr, code := r.run(t, "stop", full); code == 0 || !strings.Contains(stderr, "not a scratch server") {
		t.Errorf("stop of a foreign dir = exit %d, %q; want a refusal", code, stderr)
	}
	if got := readFile(t, filepath.Join(full, "codex", "keep")); got != "x" {
		t.Errorf("foreign file = %q, want it kept", got)
	}
	if _, err := os.Stat(r.log); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("gx ran on a refused call: %v", err)
	}
}

func TestScratchServer_WarnsAboutALongSocketPath(t *testing.T) {
	t.Parallel()
	r := newScratchRig(t)
	dir := filepath.Join(t.TempDir(), strings.Repeat("d", 100))
	if _, stderr := r.start(t, dir); !strings.Contains(stderr, "socket path") {
		t.Errorf("stderr = %q, want a socket path warning", stderr)
	}
}

func TestScratchServer_ServerThatExitsFailsStart(t *testing.T) {
	t.Parallel()
	r := newScratchRig(t)
	dir := filepath.Join(shortDir(t), "s")
	broken := filepath.Join(t.TempDir(), "gx")
	writeExe(t, broken, "#!/usr/bin/env bash\necho boom >&2\nexit 7\n")
	r.env = append(r.env, "SCRATCH_GX="+broken)

	stdout, stderr, code := r.run(t, "start", dir)
	if code == 0 || stdout != "" || !strings.Contains(stderr, "boom") {
		t.Errorf("start = exit %d, stdout %q, stderr %q; want a failure showing the server log", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "codex")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("codex dir after a failed start: %v, want it deleted", err)
	}
}
