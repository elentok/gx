package brief

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/brief/machine"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/gocachegate"
	"github.com/elentok/gx/testutil"
)

// runBriefCmd drives `gx brief` and returns stdout and the exit code.
func runBriefCmd(t *testing.T, cwd string, args ...string) (string, int) {
	t.Helper()
	return runBriefSampled(t, nil, cwd, args...)
}

// runBriefSampled is runBriefCmd with the machine reader injected.
func runBriefSampled(t *testing.T, sample machine.SampleFunc, cwd string, args ...string) (string, int) {
	t.Helper()
	var out bytes.Buffer
	d := Deps{Sample: sample, Env: cmdbase.Env{Stdout: &out, Stderr: &out, Getwd: func() (string, error) { return cwd, nil }, Env: cmdtest.EnvFor(t)}}
	err := cmdtest.Run(t, d.Env, append([]string{"brief"}, args...), New(d))
	var ee *cmdbase.ExitError
	if errors.As(err, &ee) {
		return out.String(), ee.Code
	}
	if err != nil {
		t.Fatalf("brief: %v", err)
	}
	return out.String(), 0
}

// goModule writes a tiny module with passing tests and returns its dir.
func goModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	testutil.WriteFile(t, dir, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, dir, "a_test.go", "package tiny\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\nfunc TestB(t *testing.T) {}\n")
	return dir
}

func lastLine(out string) string {
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	return lines[len(lines)-1]
}

// Large: test durations could be missing or wrongly scaled in the index, which needs real go test output and timing.
func TestBrief_GoTestIndexRecordsTestDurations(t *testing.T) {
	t.Parallel()
	data := cmdtest.EnvValue(cmdtest.EnvFor(t), "XDG_DATA_HOME")
	dir := t.TempDir()
	testutil.WriteFile(t, dir, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, dir, "a_test.go", "package tiny\n\nimport (\n\t\"testing\"\n\t\"time\"\n)\n\nfunc TestSlow(t *testing.T) { time.Sleep(time.Second) }\nfunc TestFast(t *testing.T) {}\n")

	if out, code := runBriefCmd(t, dir, "go-test", "./..."); code != 0 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
	entries, err := brief.ReadIndex(filepath.Join(data, "gx"))
	if err != nil || len(entries) == 0 {
		t.Fatalf("ReadIndex = %v, %v", entries, err)
	}
	got := entries[len(entries)-1].TestDurations
	if ms, ok := got["example.com/tiny.TestSlow"]; !ok || ms < 1000 || ms > 1500 {
		t.Errorf("TestSlow duration = %d (present %v), want about 1000 ms; all: %v", ms, ok, got)
	}
	if _, ok := got["example.com/tiny.TestFast"]; !ok {
		t.Errorf("TestFast missing from %v", got)
	}
}

func TestBrief_GoTestPass(t *testing.T) {
	t.Parallel()
	data := cmdtest.EnvValue(cmdtest.EnvFor(t), "XDG_DATA_HOME")
	mod := goModule(t)

	out, code := runBriefCmd(t, mod, "go-test", "./...")
	if code != 0 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
	first := strings.SplitN(out, "\n", 2)[0]
	if !strings.HasPrefix(first, "PASS") || !strings.Contains(first, "2 tests in 1 packages") {
		t.Fatalf("first line = %q", first)
	}
	logPath := lastLine(out)
	if !strings.HasPrefix(logPath, filepath.Join(data, "gx", "brief")) {
		t.Fatalf("log path %q is outside the temp data dir", logPath)
	}

	// Seam 2: the log holds the complete raw output.
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"Action":"pass"`, `"Test":"TestA"`, `"Test":"TestB"`, "=== RUN"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("log lacks %q", want)
		}
	}

	// Seam 3: one index line with exactly the fixed fields.
	lines := indexLines(t, data)
	if len(lines) != 1 {
		t.Fatalf("index lines = %d", len(lines))
	}
	var fields map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &fields); err != nil {
		t.Fatal(err)
	}
	if len(fields) != 16 {
		t.Errorf("index fields = %v", fields)
	}
	for _, k := range []string{"time", "tool", "args", "dir", "exit", "units", "duration_ms", "log", "tests", "test_durations", "attempt", "load_start", "load_end", "procs_start", "procs_end", "origin"} {
		if _, ok := fields[k]; !ok {
			t.Errorf("index lacks %q", k)
		}
	}
	if fields["tool"] != "go-test" || fields["units"] != float64(2) || fields["log"] != logPath {
		t.Errorf("index = %v", fields)
	}
	want := []any{"example.com/tiny.TestA", "example.com/tiny.TestB"}
	if !reflect.DeepEqual(fields["tests"], want) {
		t.Errorf("tests = %v, want %v", fields["tests"], want)
	}
}

// Large: a hung test could run to the package timeout or go unnamed, which needs a real go test process.
func TestBrief_GoTestHangKillsAndNamesTest(t *testing.T) {
	t.Parallel()
	// Subtests share their parent's env, so they run one after the other.
	data := cmdtest.EnvValue(cmdtest.EnvFor(t), "XDG_DATA_HOME")
	cmdtest.SetEnvFor(t, brief.EnvCheckHang, "2s")
	for _, tc := range []struct{ name, body, stuckIn string }{
		{"in the test", "func TestStuck(t *testing.T) { writePID(); stuckInBody() }\nfunc stuckInBody() { select {} }\n", "tiny.stuckInBody"},
		// The cleanup's closure carries the helper's name, not the test's.
		{"in a cleanup", "func TestStuck(t *testing.T) { writePID(); register(t) }\nfunc register(t *testing.T) { t.Cleanup(func() { stuckInCleanup() }) }\nfunc stuckInCleanup() { select {} }\n", "tiny.stuckInCleanup"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			testutil.WriteFile(t, dir, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
			testutil.WriteFile(t, dir, "a_test.go", "package tiny\n\nimport (\n\t\"os\"\n\t\"strconv\"\n\t\"testing\"\n)\n\n"+
				"func writePID() { os.WriteFile(\"pid\", []byte(strconv.Itoa(os.Getpid())), 0o600) }\n"+
				"func TestOK(t *testing.T) {}\n"+tc.body)

			start := time.Now()
			out, code := runBriefCmd(t, dir, "go-test", "-timeout=60s", "./...")
			if elapsed := time.Since(start); elapsed > 30*time.Second {
				t.Errorf("took %s, want far below the 60s package timeout", elapsed)
			}
			if code != 1 || !strings.Contains(out, "TestStuck") {
				t.Fatalf("exit = %d, want 1 naming TestStuck; out:\n%s", code, out)
			}
			if _, under, _ := strings.Cut(out, "HUNG: "); !strings.Contains(under, tc.stuckIn) {
				t.Errorf("no %s under the HUNG line:\n%s", tc.stuckIn, out)
			}
			if strings.Contains(out, "goroutine ") || strings.Contains(out, "SIGQUIT") {
				t.Errorf("the report prints raw dump lines:\n%s", out)
			}
			var e brief.IndexEntry
			lines := indexLines(t, data)
			if err := json.Unmarshal([]byte(lines[len(lines)-1]), &e); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(e.Failed, []string{"example.com/tiny.TestStuck"}) {
				t.Errorf("failed = %v", e.Failed)
			}
			log, err := os.ReadFile(e.Log)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(log), "SIGQUIT: quit") || !strings.Contains(string(log), "goroutine ") {
				t.Errorf("the log lacks the dump:\n%s", log)
			}
			written, err := os.ReadFile(filepath.Join(dir, "pid"))
			if err != nil {
				t.Fatal(err)
			}
			pid, err := strconv.Atoi(string(written))
			if err != nil {
				t.Fatal(err)
			}
			if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
				t.Errorf("test process %d is still there: %v", pid, err)
			}
		})
	}
}

func TestBrief_IndexInRepoCarriesBranchTreeAndCheckRun(t *testing.T) {
	t.Parallel()
	data := cmdtest.EnvValue(cmdtest.EnvFor(t), "XDG_DATA_HOME")
	cmdtest.SetEnvFor(t, brief.EnvCheckRun, "run-1")
	repo := testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, repo, "a_test.go", "package tiny\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\nfunc TestB(t *testing.T) { t.Fail() }\n")

	if out, code := runBriefCmd(t, repo, "go-test", "./..."); code != 1 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
	var e brief.IndexEntry
	if err := json.Unmarshal([]byte(indexLines(t, data)[0]), &e); err != nil {
		t.Fatal(err)
	}
	tree, err := history.TreeID(repo)
	if err != nil {
		t.Fatal(err)
	}
	if e.Branch != "main" || e.TreeID != tree || e.CheckRun != "run-1" {
		t.Errorf("branch %q, tree %q (want %q), check run %q", e.Branch, e.TreeID, tree, e.CheckRun)
	}
	if !reflect.DeepEqual(e.Tests, []string{"example.com/tiny.TestA", "example.com/tiny.TestB"}) ||
		!reflect.DeepEqual(e.Failed, []string{"example.com/tiny.TestB"}) {
		t.Errorf("tests %v, failed %v", e.Tests, e.Failed)
	}
}

func TestBrief_GoToolsHoldCacheGate(t *testing.T) {
	bin := t.TempDir()
	started := filepath.Join(t.TempDir(), "started")
	release := filepath.Join(t.TempDir(), "release")
	script := "#!/bin/sh\ntouch '" + started + "'\nwhile [ ! -e '" + release + "' ]; do sleep 0.02; done\n"
	testutil.WriteFile(t, bin, "go", script)
	if err := os.Chmod(filepath.Join(bin, "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmdtest.PrependPath(t, bin)
	stateDir, err := config.DirsFrom(cmdtest.EnvFor(t)).StateDir()
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan int)
	go func() {
		_, code := runBriefCmd(t, t.TempDir(), "go-vet", "./...")
		done <- code
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("fake go never started")
		}
		time.Sleep(20 * time.Millisecond)
	}
	gate := gocachegate.Deps{Cap: 150 * time.Millisecond, Scan: func() (bool, error) { return false, nil }, Logf: func(string, ...any) {}}
	probe := func() bool {
		rel, capPassed, err := gate.WaitExclusive(context.Background(), stateDir)
		if err != nil {
			t.Fatal(err)
		}
		rel()
		return capPassed
	}
	if !probe() {
		t.Error("gate not held while go-vet runs")
	}
	if err := os.WriteFile(release, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if code := <-done; code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if probe() {
		t.Error("gate still held after go-vet ended")
	}
}

func TestBrief_GoTestArgs(t *testing.T) {
	bin := t.TempDir()
	rec := filepath.Join(t.TempDir(), "args")
	script := "#!/bin/sh\npwd > '" + rec + "'\nfor a in \"$@\"; do echo \"$a\" >> '" + rec + "'; done\n"
	testutil.WriteFile(t, bin, "go", script)
	if err := os.Chmod(filepath.Join(bin, "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmdtest.PrependPath(t, bin)
	proj := evalSymlinks(t, t.TempDir())

	_, code := runBriefCmd(t, t.TempDir(), "-C", proj, "go-test", "-v", "-run", "TestX", "-count=1", "./a", "./b")
	// The fake go runs no tests, so the -run filter matches nothing and fails.
	if code != 1 {
		t.Fatalf("exit = %d", code)
	}
	raw, err := os.ReadFile(rec)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if evalSymlinks(t, got[0]) != proj {
		t.Errorf("ran in %q, want %q", got[0], proj)
	}
	want := []string{"test", "-json", "-timeout=30m", "-run", "TestX", "-count=1", "./a", "./b"}
	if strings.Join(got[1:], " ") != strings.Join(want, " ") {
		t.Errorf("args = %v, want %v", got[1:], want)
	}
}

func evalSymlinks(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestBrief_NoTestsRan(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFile(t, dir, "go.mod", "module example.com/empty\n\ngo 1.21\n")
	testutil.WriteFile(t, dir, "x.go", "package empty\n")

	out, code := runBriefCmd(t, dir, "go-test", "./...")
	if code != 1 || !strings.HasPrefix(out, "FAIL go-test: no tests ran in ") {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}

	// gx check runs go-test on every changed package, with tests or without.
	cmdtest.SetEnvFor(t, brief.EnvCheckRun, "run-1")
	out, code = runBriefCmd(t, dir, "go-test", "./...")
	if code != 0 || !strings.HasPrefix(out, "PASS go-test: no tests ran in ") {
		t.Fatalf("under gx check: exit = %d, out:\n%s", code, out)
	}
}

func TestBrief_GoTestReportsSkips(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFile(t, dir, "go.mod", "module example.com/skips\n\ngo 1.21\n")
	testutil.WriteFile(t, dir, "x_test.go", `package skips

import "testing"

func TestReal(t *testing.T) {}

func TestSkipped(t *testing.T) { t.Skip("not set") }
`)

	out, code := runBriefCmd(t, dir, "go-test", "./...")
	if code != 0 || !strings.HasPrefix(out, "PASS go-test: 1 tests in 1 packages, 1 skipped in ") {
		t.Errorf("one skip: exit = %d, out:\n%s", code, out)
	}
	const line = "\nskipped: example.com/skips: TestSkipped: not set\n"
	if !strings.Contains(out, line) {
		t.Errorf("one skip: want %q in:\n%s", line, out)
	}
	out, code = runBriefCmd(t, dir, "go-test", "-run", "^TestSkipped$", "./...")
	if code != 1 || !strings.HasPrefix(out, "FAIL go-test: no tests ran, 1 skipped in ") || !strings.Contains(out, line) {
		t.Errorf("only skips: exit = %d, out:\n%s", code, out)
	}
}

func TestBrief_RunFilterMatchingNothingFails(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFile(t, dir, "go.mod", "module example.com/empty\n\ngo 1.21\n")
	testutil.WriteFile(t, dir, "x.go", "package empty\n")
	testutil.WriteFile(t, dir, "x_test.go", "package empty\n\nimport \"testing\"\n\nfunc TestReal(t *testing.T) {}\n")

	out, code := runBriefCmd(t, dir, "go-test", "-run", "^TestNope$", "./...")
	if code != 1 || !strings.Contains(out, "-run '^TestNope$' matched no tests") {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
}

func TestBrief_GoMissingExits2(t *testing.T) {
	cmdtest.SetEnvFor(t, "PATH", t.TempDir())

	out, code := runBriefCmd(t, t.TempDir(), "go-test")
	if code != 2 {
		t.Fatalf("exit = %d", code)
	}
	if n := len(strings.Split(strings.TrimRight(out, "\n"), "\n")); n != 1 {
		t.Errorf("want one line, got %d:\n%s", n, out)
	}
}

func TestBrief_UsageErrorsExit2WithOneLine(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"unknown tool", []string{"nosuch"}, "nosuch"},
		{"bare -C", []string{"-C", "dir"}, "missing tool"},
		{"bare -C glued", []string{"-Cdir"}, "missing tool"},
		{"-C after tool", []string{"vitest", "-C", "webui", "run"}, "put -C before the tool"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, code := runBriefCmd(t, t.TempDir(), tc.args...)
			if code != 2 {
				t.Fatalf("exit = %d, out:\n%s", code, out)
			}
			if n := len(strings.Split(strings.TrimRight(out, "\n"), "\n")); n != 1 {
				t.Errorf("want one line, got %d:\n%s", n, out)
			}
			if !strings.Contains(out, tc.want) {
				t.Errorf("want %q in:\n%s", tc.want, out)
			}
		})
	}
}

// Large: failed repeats could count as passed or lose their message and exit code, which needs real go test runs.
func TestBrief_RepeatRuns(t *testing.T) {
	dir := goModule(t)
	out, code := runBriefCmd(t, dir, "go-test", "--repeat", "3", "--parallel", "2")
	if code != 0 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
	if !strings.HasPrefix(out, "3 runs: 3 passed, 0 failed") {
		t.Errorf("out:\n%s", out)
	}
	testutil.WriteFile(t, dir, "b_test.go", "package tiny\n\nimport \"testing\"\n\nfunc TestBad(t *testing.T) { t.Fatal(\"boom\") }\n")
	out, code = runBriefCmd(t, dir, "go-test", "--repeat=2")
	if code != 1 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
	if !strings.HasPrefix(out, "2 runs: 0 passed, 2 failed") || !strings.HasSuffix(lastLine(out), ".log") {
		t.Errorf("out:\n%s", out)
	}
	if !strings.Contains(out, "TestBad") || !strings.Contains(out, "boom") {
		t.Errorf("want the failing test and its message, got:\n%s", out)
	}
}

// countingModule is a module whose test appends a line to a file outside it,
// and returns that file. Its source embeds the file path, so no older Go cache
// entry can answer.
func countingModule(t *testing.T) (dir, counter string) {
	t.Helper()
	dir = t.TempDir()
	counter = filepath.Join(t.TempDir(), "runs")
	testutil.WriteFile(t, dir, "go.mod", "module example.com/counting\n\ngo 1.21\n")
	src := `package counting

import (
	"flag"
	"os"
	"testing"
)

var extra = flag.String("extra", "", "")

func TestCount(t *testing.T) {
	f, err := os.OpenFile(%q, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString("run " + *extra + "\n"); err != nil {
		t.Fatal(err)
	}
}
`
	testutil.WriteFile(t, dir, "a_test.go", fmt.Sprintf(src, counter))
	return dir, counter
}

func countLines(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Count(string(b), "\n")
}

// Large: the go test cache could answer a repeat without running it, which needs the real go tool.
func TestBrief_RepeatExecutesEveryRunDespiteTheGoTestCache(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want int
	}{
		{"no count", []string{"go-test", "--repeat", "3", "."}, 3},
		{"callers count kept", []string{"go-test", "--repeat", "3", "-count=2", "."}, 6},
		{"args reach the test binary", []string{"go-test", "--repeat", "2", ".", "-args", "-extra=hi"}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, counter := countingModule(t)
			out, code := runBriefCmd(t, dir, tc.args...)
			if code != 0 {
				t.Fatalf("exit = %d, out:\n%s", code, out)
			}
			if got := countLines(t, counter); got != tc.want {
				t.Errorf("test ran %d times, want %d, out:\n%s", got, tc.want, out)
			}
			if tc.name == "args reach the test binary" {
				b, _ := os.ReadFile(counter)
				if !strings.Contains(string(b), "run hi") {
					t.Errorf("-extra=hi did not reach the test binary: %q", b)
				}
			}
		})
	}
}

func TestBrief_RepeatRefusals(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"other tool", []string{"tsc", "--repeat", "2"}, "only with go-test and vitest"},
		{"parallel above cap", []string{"go-test", "--repeat", "2", "--parallel", "5"}, "at most 4"},
		{"bad count", []string{"go-test", "--repeat", "x"}, "positive number"},
		{"missing count", []string{"go-test", "--repeat"}, "positive number"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, code := runBriefCmd(t, t.TempDir(), tc.args...)
			if code != 2 || !strings.Contains(out, tc.want) {
				t.Fatalf("exit = %d, want 2 with %q, out:\n%s", code, tc.want, out)
			}
		})
	}
}

func TestBrief_ParallelWithoutRepeatIsTheToolsOwn(t *testing.T) {
	out, code := runBriefCmd(t, goModule(t), "go-test", "-parallel", "9")
	if code != 0 || strings.Contains(out, "runs:") {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
}

func TestBrief_NoArgsAndHelpPrintHelp(t *testing.T) {
	for _, args := range [][]string{{}, {"-h"}} {
		out, code := runBriefCmd(t, t.TempDir(), args...)
		if code != 0 || !strings.Contains(out, "Exit 0 means pass") {
			t.Errorf("args %v: exit = %d, out:\n%s", args, code, out)
		}
	}
}

func TestBrief_UnwritableLogExits2(t *testing.T) {
	data := cmdtest.EnvValue(cmdtest.EnvFor(t), "XDG_DATA_HOME")
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(data, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(data, 0o700) })
	if f, err := os.Create(filepath.Join(data, "probe")); err == nil {
		f.Close()
		t.Skip("directory permissions are not enforced (running as root?)")
	}

	out, code := runBriefCmd(t, goModule(t), "go-test", "./...")
	if code != 2 {
		t.Fatalf("exit = %d", code)
	}
	if strings.Contains(out, ".log") || len(strings.Split(strings.TrimRight(out, "\n"), "\n")) != 1 {
		t.Errorf("want one line without a log path:\n%s", out)
	}
}

// failingModule has 7 failing tests in package a: one fails with a 30-line
// message, one with a 1000-character line after a short first line (the first
// line is never cut). Package bad does not build.
func failingModule(t *testing.T, withBuildError bool) string {
	t.Helper()
	dir := t.TempDir()
	testutil.WriteFile(t, dir, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	src := "package a\n\nimport (\n\t\"fmt\"\n\t\"strings\"\n\t\"testing\"\n)\n\n" +
		"func TestLong(t *testing.T) {\n\tvar msg []string\n\tfor i := 0; i < 30; i++ {\n\t\tmsg = append(msg, fmt.Sprintf(\"long line %d\", i))\n\t}\n\tt.Error(strings.Join(msg, \"\\n\"))\n}\n" +
		"func TestWide(t *testing.T) { t.Error(\"first\\n\" + strings.Repeat(\"x\", 1000)) }\n"
	for _, n := range []string{"C", "D", "E", "F", "G"} {
		src += "func Test" + n + "(t *testing.T) { t.Error(\"boom " + n + "\") }\n"
	}
	for _, sub := range []string{"a", "bad"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	testutil.WriteFile(t, dir, "a/a_test.go", src)
	if withBuildError {
		testutil.WriteFile(t, dir, "bad/b.go", "package bad\n\nfunc F() int { return \"x\" }\n")
		testutil.WriteFile(t, dir, "bad/b_test.go", "package bad\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) {}\n")
	}
	return dir
}

func TestResolveRelativeC(t *testing.T) {
	t.Parallel()
	repo := testutil.TempRepo(t)
	web := filepath.Join(repo, "webui")
	epics := filepath.Join(web, "src", "epics")
	nested := filepath.Join(epics, "webui")
	testutil.Mkdir(t, epics)
	rec := nodeStub(t, web, "vitest", "vitest-pass.json", 0)

	for _, cwd := range []string{repo, web, epics} {
		out, code := runBriefCmd(t, cwd, "-C", "webui", "vitest")
		if code != 0 {
			t.Fatalf("from %s: exit %d, out:\n%s", cwd, code, out)
		}
		if got := evalSymlinks(t, recorded(t, rec)[0]); got != web {
			t.Errorf("from %s: ran in %q, want %q", cwd, got, web)
		}
	}

	testutil.Mkdir(t, nested)
	nestedRec := nodeStub(t, nested, "vitest", "vitest-pass.json", 0)
	if out, code := runBriefCmd(t, epics, "-C", "webui", "vitest"); code != 0 {
		t.Fatalf("exit %d, out:\n%s", code, out)
	}
	if got := evalSymlinks(t, recorded(t, nestedRec)[0]); got != nested {
		t.Errorf("a cwd-relative directory must win: ran in %q", got)
	}

	out, code := runBriefCmd(t, epics, "-C", "nope", "vitest")
	if want := "brief: -C nope: no such directory"; code != 2 || !strings.HasPrefix(out, want) {
		t.Errorf("exit %d, out:\n%s\nwant %q", code, out, want)
	}
}

func TestBrief_GoTestFailures(t *testing.T) {
	t.Parallel()
	data := cmdtest.EnvValue(cmdtest.EnvFor(t), "XDG_DATA_HOME")
	mod := failingModule(t, false)

	out, code := runBriefCmd(t, mod, "go-test", "-count=1", "./...")
	if code != 1 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}

	// Seam 1: limits, order and the cut notice.
	if !strings.Contains(out, "example.com/tiny/a\n") {
		t.Errorf("no package heading:\n%s", out)
	}
	if !strings.Contains(out, "long line 3") || strings.Contains(out, "long line 4") {
		t.Errorf("TestLong is not limited to the assertion line plus 3:\n%s", out)
	}
	if !strings.Contains(out, "more lines cut") {
		t.Errorf("no cut notice for lines:\n%s", out)
	}
	if strings.Contains(out, strings.Repeat("x", 301)) || !strings.Contains(out, "x[") || !strings.Contains(out, "more chars cut, search the log: gx brief failures "+lastLine(out)+" example.com/tiny/a.TestWide]") {
		t.Errorf("wide line not cut at 300:\n%s", out)
	}
	// Failures come in source order: Long, Wide, C, D, E are shown in full
	// (C, D, E have "boom" text); F and G are by name only.
	if n := strings.Count(out, "boom "); n != 3 {
		t.Errorf("units with boom text = %d, want 3 (7 failing, 5 in full, 2 by name):\n%s", n, out)
	}
	if !strings.Contains(out, "2 more failures are listed by name only") {
		t.Errorf("by-name notice missing:\n%s", out)
	}

	// Seam 3: the re-run line covers all 7 failing tests, anchored.
	var rerun string
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "re-run only the failing tests: ") {
			rerun = l
		}
	}
	for _, want := range []string{"gx brief go-test -count=1 example.com/tiny/a -run '^(", "TestLong", "TestWide", "TestC", "TestG", ")$'"} {
		if !strings.Contains(rerun, want) {
			t.Errorf("re-run line lacks %q: %q", want, rerun)
		}
	}

	// Seam 5: the log path is last, holds the cut text, and the index counts units.
	logPath := lastLine(out)
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "long line 29") || !strings.Contains(string(raw), strings.Repeat("x", 1000)) {
		t.Errorf("log lacks the cut text")
	}
	var fields map[string]any
	if err := json.Unmarshal([]byte(indexLines(t, data)[0]), &fields); err != nil {
		t.Fatal(err)
	}
	if fields["exit"] != float64(1) || fields["units"] != float64(7) {
		t.Errorf("index = %v", fields)
	}
}

// Seam 2: a package that does not build is one unit named by the package, and
// the other package's failures are still reported.
func TestBrief_GoTestBuildErrorIsOneUnit(t *testing.T) {
	t.Parallel()
	out, code := runBriefCmd(t, failingModule(t, true), "go-test", "-count=1", "./...")
	if code != 1 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
	if !strings.Contains(out, "example.com/tiny/bad\n  build failed\n") || !strings.Contains(out, "cannot use") {
		t.Errorf("build unit missing:\n%s", out)
	}
	if !strings.Contains(out, "TestLong") || !strings.Contains(out, "8 failed") {
		t.Errorf("other package's failures lost:\n%s", out)
	}
	if !strings.Contains(out, "re-run only the failing tests: ") || strings.Contains(out, "|TestB)") || strings.Contains(out, "(TestB|") {
		t.Errorf("re-run line should cover tests only:\n%s", out)
	}
}

func TestBrief_GoTestRerunKeepsArgsAndC(t *testing.T) {
	t.Parallel()
	mod := failingModule(t, false)

	out, code := runBriefCmd(t, t.TempDir(), "-C", mod, "go-test", "-run", "TestC|TestD", "-count=1", "./a")
	if code != 1 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
	want := "re-run only the failing tests: gx brief -C " + mod + " go-test -count=1 example.com/tiny/a -run '^(TestC|TestD)$'"
	if !strings.Contains(out, want) {
		t.Errorf("want %q in:\n%s", want, out)
	}
}

func TestBrief_GoTestBuildErrorOnlyHasNoRerun(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	testutil.WriteFile(t, dir, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, dir, "b.go", "package bad\n\nfunc F() int { return \"x\" }\n")
	testutil.WriteFile(t, dir, "b_test.go", "package bad\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) {}\n")

	out, code := runBriefCmd(t, dir, "go-test", "./...")
	if code != 1 || strings.Contains(out, "re-run") || !strings.Contains(out, "build failed") {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
}

func TestBrief_GoTestPanicBeforeAnyTest(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	testutil.WriteFile(t, dir, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, dir, "p_test.go", "package p\n\nimport \"testing\"\n\nfunc TestMain(m *testing.M) { panic(\"boom\") }\nfunc TestP(t *testing.T) {}\n")

	out, code := runBriefCmd(t, dir, "go-test", "./...")
	if code != 1 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
	if !strings.Contains(out, "panic: boom") || !strings.Contains(out, "package failed") ||
		strings.Contains(out, `{"Time"`) || !strings.Contains(out, "re-run only the failing tests: gx brief go-test example.com/tiny\n") {
		t.Errorf("unexpected report:\n%s", out)
	}
	if _, err := os.Stat(lastLine(out)); err != nil {
		t.Errorf("last line is not the log: %v", err)
	}
}

func TestBrief_GoTestExitInsideATestNamesItAsUnfinished(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	testutil.WriteFile(t, dir, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, dir, "p_test.go", "package p\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestOk(t *testing.T) {}\nfunc TestQuits(t *testing.T) { os.Exit(1) }\n")

	out, code := runBriefCmd(t, dir, "go-test", "./...")
	if code != 1 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
	if !strings.Contains(out, "started and never finished: TestQuits\n") || !strings.Contains(out, "-run '^(TestQuits)$'") {
		t.Errorf("unexpected report:\n%s", out)
	}
}
