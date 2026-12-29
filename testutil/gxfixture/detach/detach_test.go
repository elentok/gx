package detach_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/syshealth"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

// claudeHelperEnv makes this test binary, copied to a file named claude, run one
// command and then live until its stdin closes.
const claudeHelperEnv = "GXF_TEST_CLAUDE_HELPER"

func TestMain(m *testing.M) {
	// Before Run, which builds the binaries.
	if os.Getenv(claudeHelperEnv) != "" {
		os.Exit(runClaudeHelper())
	}
	os.Exit(fixturetest.Run(m, nil))
}

func runClaudeHelper() int {
	cmd := fixturetest.ProgramCommand(os.Environ(), os.Args[1], os.Args[2:]...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println(strings.Join(strings.Fields(out.String()), " "))
	_, _ = io.Copy(io.Discard, os.Stdin)
	return 0
}

// startBed gives one test its own TMPDIR, so that the root dirs under it are
// only those of the test's fixtures.
type startBed struct {
	t   *testing.T
	tmp string
	env []string
}

func newStartBed(t *testing.T, env ...string) *startBed {
	t.Helper()
	t.Parallel()
	tmp, err := os.MkdirTemp("/tmp", "st")
	if err != nil {
		t.Fatal(err)
	}
	// `start` and `stop` refuse the Codex sandbox, which a test run can inherit.
	b := &startBed{t: t, tmp: tmp, env: append(append(os.Environ(), "TMPDIR="+tmp, "CODEX_SANDBOX="), env...)}
	t.Cleanup(func() {
		for _, pid := range b.recordedPIDs() {
			_ = b.command("stop", strconv.Itoa(pid)).Run()
		}
		_ = os.RemoveAll(tmp)
	})
	return b
}

func (b *startBed) command(args ...string) *exec.Cmd {
	return fixturetest.FixtureCommand(b.env, args...)
}

func startArgs(gx string, args ...string) []string {
	return append([]string{"start", "--gx", gx, "--fakeclaude", fixturetest.FakeBin,
		"--fakegh", fixturetest.FakeGHBin, "--fakesecurity", fixturetest.FakeSecurityBin}, args...)
}

func (b *startBed) start(args ...string) (stdout, stderr string, err error) {
	cmd := b.command(startArgs(fixturetest.GxBin, args...)...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	return out.String(), errOut.String(), err
}

func (b *startBed) roots() []string {
	roots, _ := filepath.Glob(filepath.Join(b.tmp, "gxf*"))
	return roots
}

func (b *startBed) recordedPIDs() (pids []int) {
	files, _ := filepath.Glob(filepath.Join(b.tmp, "gxf*", "fixture.pid"))
	for _, file := range files {
		var rec struct {
			PID int `json:"pid"`
		}
		data, err := os.ReadFile(file)
		if err == nil && json.Unmarshal(data, &rec) == nil {
			pids = append(pids, rec.PID)
		}
	}
	return pids
}

// gxWrapper is a gx that runs body before the real one.
func (b *startBed) gxWrapper(body string) string {
	b.t.Helper()
	path := filepath.Join(b.tmp, "gx")
	script := fmt.Sprintf("#!/bin/sh\n%s\nexec '%s' \"$@\"\n", body, fixturetest.GxBin)
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		b.t.Fatal(err)
	}
	return path
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	deadline := time.After(20 * time.Second)
	for !ok() {
		select {
		case <-deadline:
			t.Fatalf("timed out waiting for %s", what)
		case <-tick.C:
		}
	}
}

func waitGone(t *testing.T, what string, pid int) {
	t.Helper()
	waitFor(t, what+" "+strconv.Itoa(pid)+" to end", func() bool { return !syshealth.PidAlive(pid) })
}

// waitPIDs reads the pids a gxWrapper wrote to file, once it has written them.
func waitPIDs(t *testing.T, file string, n int, early <-chan error) []int {
	t.Helper()
	var pids []int
	waitFor(t, "the gx wrapper's pids", func() bool {
		select {
		case err := <-early:
			t.Fatalf("start ended before the wrapper ran: %v", err)
		default:
		}
		data, _ := os.ReadFile(file)
		pids = nil
		for f := range strings.FieldsSeq(string(data)) {
			pid, _ := strconv.Atoi(f)
			pids = append(pids, pid)
		}
		return len(pids) == n && strings.HasSuffix(string(data), "\n")
	})
	return pids
}

// hangingGx hangs where when holds, as a child that names no root dir, and
// writes the fixture's pid and its own to the returned file.
func (b *startBed) hangingGx(when string) (gx, marker string) {
	marker = filepath.Join(b.tmp, "hung")
	return b.gxWrapper(fmt.Sprintf("if %s; then\n  echo \"$PPID $$\" > '%s'\n  exec sleep 600\nfi", when, marker)), marker
}

const onServerRun = `[ "$1" = server ] && [ $# -eq 1 ]`

func (b *startBed) startInBackground(gx, scenario string) (cmd *exec.Cmd, done <-chan error, stderr *bytes.Buffer) {
	b.t.Helper()
	cmd = b.command(startArgs(gx, scenario)...)
	stderr = &bytes.Buffer{}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		b.t.Fatal(err)
	}
	ch := make(chan error, 1)
	go func() { ch <- cmd.Wait() }()
	b.t.Cleanup(func() { _ = cmd.Process.Kill() })
	return cmd, ch, stderr
}

func outputPID(t *testing.T, stdout string) int {
	t.Helper()
	var res struct {
		PID int `json:"pid"`
	}
	if err := json.Unmarshal([]byte(stdout), &res); err != nil || res.PID == 0 {
		t.Fatalf("no pid in the output: %v\n%s", err, stdout)
	}
	return res.PID
}

func TestStartReturnsWhenReady(t *testing.T) {
	b := newStartBed(t)

	stdout, stderr, err := b.start("ready")
	if err != nil {
		t.Fatalf("start: %v\n%s", err, stderr)
	}
	var fields map[string]any
	if err := json.Unmarshal([]byte(stdout), &fields); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout)
	}
	if fields["web_url"] == nil {
		t.Errorf("no web_url in %s", stdout)
	}
	for _, key := range []string{"cookie", "password", "totp_secret"} {
		if _, ok := fields[key]; ok {
			t.Errorf("stdout carries the key %q", key)
		}
	}
	if !strings.Contains(stdout, "\n  \"web_url\":") {
		t.Errorf("web_url is not on its own line:\n%s", stdout)
	}
	pid := outputPID(t, stdout)
	if !syshealth.PidAlive(pid) {
		t.Errorf("fixture %d is gone after start returned", pid)
	}
	if want := fmt.Sprintf("go run ./testutil/gxfixture stop %d", pid); !strings.Contains(stderr, want) {
		t.Errorf("stderr does not name %q:\n%s", want, stderr)
	}
}

func TestStartEnvPrintsExportsWithoutSecrets(t *testing.T) {
	b := newStartBed(t)

	stdout, stderr, err := b.start("--env", "ready")
	if err != nil {
		t.Fatalf("start: %v\n%s", err, stderr)
	}
	for line := range strings.SplitSeq(strings.TrimSuffix(stdout, "\n"), "\n") {
		if !strings.HasPrefix(line, "export ") {
			t.Errorf("not an export line: %q", line)
		}
	}
	if strings.Contains(stdout, "GXF_WEB_COOKIE") {
		t.Error("stdout carries GXF_WEB_COOKIE")
	}
	m := regexp.MustCompile(`export GXF_PID='(\d+)'`).FindStringSubmatch(stdout)
	if m == nil {
		t.Fatalf("no GXF_PID in:\n%s", stdout)
	}
	if recorded := b.recordedPIDs(); len(recorded) != 1 || strconv.Itoa(recorded[0]) != m[1] {
		t.Errorf("GXF_PID = %s, fixtures running %v", m[1], recorded)
	}
}

func TestStartRefusesAndLeavesNoRoot(t *testing.T) {
	for name, tc := range map[string]struct {
		args   []string
		reason string
	}{
		"second name":      {[]string{"ready", "second"}, `unexpected second name "second"`},
		"unknown scenario": {[]string{"no-such-scenario"}, `unknown scenario "no-such-scenario"`},
		"fakecodex":        {[]string{"--fakecodex", "/nonexistent", "ready"}, "not an executable file"},
	} {
		t.Run(name, func(t *testing.T) {
			b := newStartBed(t)

			stdout, stderr, err := b.start(tc.args...)

			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 1 {
				t.Errorf("err = %v, want exit 1", err)
			}
			if !strings.Contains(stderr, tc.reason) {
				t.Errorf("stderr does not say %q:\n%s", tc.reason, stderr)
			}
			if stdout != "" {
				t.Errorf("stdout = %q", stdout)
			}
			if roots := b.roots(); len(roots) != 0 {
				t.Errorf("root dirs left: %v", roots)
			}
		})
	}
}

func TestStartCleansUpAfterAFixtureKilledBeforeReady(t *testing.T) {
	b := newStartBed(t)
	gx, marker := b.hangingGx(onServerRun)
	_, done, stderr := b.startInBackground(gx, "ready")
	pids := waitPIDs(t, marker, 2, done)

	if err := syscall.Kill(pids[0], syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}

	var exit *exec.ExitError
	if err := <-done; !errors.As(err, &exit) || exit.ExitCode() != 1 {
		t.Errorf("err = %v, want exit 1\n%s", err, stderr)
	}
	if roots := b.roots(); len(roots) != 0 {
		t.Errorf("root dirs left: %v", roots)
	}
	waitGone(t, "the session member", pids[1])
}

func TestStartKilledBeforeReadyTakesTheFixtureWithIt(t *testing.T) {
	for name, tc := range map[string]struct{ scenario, when, limit string }{
		"during the server start": {"ready", onServerRun, "1m"},
		// A seeding step that does not watch for the shutdown.
		"during a seeding step": {"chat-sessions", `[ "$1" = afk ]`, "1s"},
	} {
		t.Run(name, func(t *testing.T) {
			b := newStartBed(t, "GXFIXTURE_STOP_LIMIT="+tc.limit)
			gx, marker := b.hangingGx(tc.when)
			cmd, done, _ := b.startInBackground(gx, tc.scenario)
			pids := waitPIDs(t, marker, 2, done)

			if err := cmd.Process.Kill(); err != nil {
				t.Fatal(err)
			}

			waitGone(t, "the fixture", pids[0])
			waitGone(t, "the seeding step", pids[1])
			waitFor(t, "the root dir to go", func() bool { return len(b.roots()) == 0 })
		})
	}
}

func TestStartStopAfterAHardKillEndsTheWholeSession(t *testing.T) {
	b := newStartBed(t)
	marker := filepath.Join(b.tmp, "stray")
	gx := b.gxWrapper(fmt.Sprintf("if %s; then\n  sleep 600 </dev/null >/dev/null 2>&1 &\n  echo $! > '%s'\nfi", onServerRun, marker))
	cmd := b.command(startArgs(gx, "ready")...)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	pid := outputPID(t, string(out))
	stray := waitPIDs(t, marker, 1, nil)[0]
	t.Cleanup(func() { _ = syscall.Kill(stray, syscall.SIGKILL) })

	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	waitGone(t, "the killed fixture", pid)
	if out, err := b.command("stop", strconv.Itoa(pid)).CombinedOutput(); err != nil {
		t.Fatalf("stop: %v\n%s", err, out)
	}

	waitGone(t, "the session member", stray)
	if roots := b.roots(); len(roots) != 0 {
		t.Errorf("root dirs left: %v", roots)
	}
}

func TestStartFixtureEndsWithItsClaudeAncestor(t *testing.T) {
	t.Parallel()
	// The second folder is the shape of a harness under macOS's Application Support.
	for name, dir := range map[string]string{"plain path": "", "path with a space": "Application Support"} {
		t.Run(name, func(t *testing.T) { endsWithClaudeAncestor(t, dir) })
	}
}

// endsWithClaudeAncestor runs `start` from a helper named claude in dir, under
// the test's TMPDIR.
func endsWithClaudeAncestor(t *testing.T, dir string) {
	b := newStartBed(t)
	claude := filepath.Join(b.tmp, dir, "claude")
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(claude), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(claude, self, 0o755); err != nil {
		t.Fatal(err)
	}
	helper := fixturetest.ProgramCommand(append(b.env, claudeHelperEnv+"=1"), claude, append([]string{fixturetest.FixtureBin}, startArgs(fixturetest.GxBin, "ready")...)...)
	var stderr bytes.Buffer
	helper.Stderr = &stderr
	stdin, err := helper.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := helper.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := helper.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = helper.Process.Kill() })
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("helper: %v\n%s", err, &stderr)
	}
	pid := outputPID(t, line)

	// Staying up has no event to wait for: give the parent poll time to act.
	time.Sleep(2 * time.Second)
	if !syshealth.PidAlive(pid) {
		t.Fatalf("fixture %d ended while its claude ancestor lives", pid)
	}
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	if err := helper.Wait(); err != nil {
		t.Fatal(err)
	}

	waitGone(t, "the fixture", pid)
	waitFor(t, "the root dir to go", func() bool { return len(b.roots()) == 0 })
}
