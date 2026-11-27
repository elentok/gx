package check

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/selfbuild"
	"github.com/elentok/gx/testutil"
)

// runCheckCmd drives `gx check` through a mini root and returns stdout and
// the exit code.
func runCheckCmd(t *testing.T, cwd string, args ...string) (string, int) {
	t.Helper()
	return runCheckCmdLoad(t, nil, cwd, args...)
}

// runCheckCmdLoad is runCheckCmd with the load average injected.
func runCheckCmdLoad(t *testing.T, loadAvg func() float64, cwd string, args ...string) (string, int) {
	t.Helper()
	var out bytes.Buffer
	env := cmdbase.Env{
		Stdout: &out, Stderr: &out,
		Getwd: func() (string, error) { return cwd, nil },
		Env:   cmdtest.EnvFor(t),
	}
	err := cmdtest.Run(t, env, append([]string{"check"}, args...), New(Deps{Env: env, LoadAvg: loadAvg}))
	// The --full preflight line is covered by the Preflight tests; the other
	// tests read the summary path from the first line.
	text := dropPreflight(out.String())
	var ee *cmdbase.ExitError
	if errors.As(err, &ee) {
		return text, ee.Code
	}
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	return text, 0
}

// runDelegatedCheck runs `gx check` with a delegation and stdin, and returns
// stdout, stderr and the exit code.
func runDelegatedCheck(t *testing.T, del *selfbuild.Delegation, cwd string, args ...string) (string, string, int) {
	t.Helper()
	var out, errOut bytes.Buffer
	env := cmdbase.Env{
		Stdin: strings.NewReader("from-stdin\n"), Stdout: &out, Stderr: &errOut,
		Getwd: func() (string, error) { return cwd, nil },
		Env:   cmdtest.EnvFor(t),
	}
	err := cmdtest.Run(t, env, append([]string{"check"}, args...), New(Deps{Env: env, Delegation: del}))
	var ee *cmdbase.ExitError
	if errors.As(err, &ee) {
		return out.String(), errOut.String(), ee.Code
	}
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	return out.String(), errOut.String(), 0
}

func TestCheck_GxCheckoutRerunsTheBuiltBinary(t *testing.T) {
	repo := cmdtest.GxCheckout(t)
	testutil.Mkdir(t, filepath.Join(repo, ".gx"))
	// A config this gx cannot read: delegation happens before it is parsed.
	testutil.WriteFile(t, repo, ".gx/checks.json", `{"newkind":"x"}`)
	sub := filepath.Join(repo, ".gx")
	real, err := filepath.EvalSymlinks(sub)
	if err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{{"--kind", "guards"}, {"--flag-of-a-newer-gx"}} {
		full := append([]string{"check"}, args...)
		out, errOut, code := runDelegatedCheck(t, cmdtest.FakeDelegation(full...), sub, args...)

		if code != cmdtest.FakeCheckoutExit {
			t.Fatalf("exit = %d, want %d\n%s%s", code, cmdtest.FakeCheckoutExit, out, errOut)
		}
		lines := map[string]string{}
		for _, l := range strings.Split(out, "\n") {
			k, v, _ := strings.Cut(l, "=")
			lines[k] = v
		}
		if lines["args"] != strings.Join(full, " ") || lines["cwd"] != real {
			t.Errorf("args = %q, cwd = %q, want %q in %q", lines["args"], lines["cwd"], full, real)
		}
		if lines["path0"] == "" || lines["path0"] != lines["self"] {
			t.Errorf("first PATH dir = %q, want the binary's %q", lines["path0"], lines["self"])
		}
		if !strings.Contains(out, "from-stdin") || errOut != "to-stderr\n" {
			t.Errorf("stdin/stderr not passed through: out = %q, err = %q", out, errOut)
		}
	}
}

func TestCheck_OtherRepoBuildsNothing(t *testing.T) {
	repo := checkRepo(t, `{"lint":"true"}`)
	del := cmdtest.FakeDelegation("check")
	del.Build = func(string, string) error {
		t.Error("build ran outside a gx checkout")
		return nil
	}

	out, errOut, code := runDelegatedCheck(t, del, repo, "--full")

	if code != 0 || errOut != "" {
		t.Fatalf("exit = %d, stderr = %q\n%s", code, errOut, out)
	}
}

func dropPreflight(out string) string {
	var keep []string
	for _, l := range strings.SplitAfter(out, "\n") {
		if !strings.HasPrefix(l, "load average ") && !strings.HasPrefix(l, "warning: machine is loaded") {
			keep = append(keep, l)
		}
	}
	return strings.Join(keep, "")
}

// checkRepo is a TempRepo with checksJSON committed as .gx/checks.json and a
// fresh data dir.
func checkRepo(t *testing.T, checksJSON string) string {
	t.Helper()
	repo := testutil.TempRepo(t)
	testutil.Mkdir(t, filepath.Join(repo, ".gx"))
	testutil.WriteFile(t, repo, ".gx/checks.json", checksJSON)
	testutil.CommitAll(t, repo, "checks")
	return repo
}

// logOf reads the log of kind from the run whose summary path is out's first line.
func logOf(t *testing.T, out, kind string) string {
	t.Helper()
	summary := strings.SplitN(out, "\n", 2)[0]
	data, err := os.ReadFile(filepath.Join(filepath.Dir(summary), kind+".log"))
	if err != nil {
		t.Fatalf("log of %s: %v\n%s", kind, err, out)
	}
	return string(data)
}

// runCheckMachine runs `gx check` with the preflight sample injected.
func runCheckMachine(t *testing.T, m check.Machine, cwd string, args ...string) (string, int) {
	t.Helper()
	var out bytes.Buffer
	env := cmdbase.Env{
		Stdout: &out, Stderr: &out,
		Getwd: func() (string, error) { return cwd, nil },
		Env:   cmdtest.EnvFor(t),
	}
	err := cmdtest.Run(t, env, append([]string{"check"}, args...),
		New(Deps{Env: env, Machine: func() check.Machine { return m }}))
	var ee *cmdbase.ExitError
	if errors.As(err, &ee) {
		return out.String(), ee.Code
	}
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	return out.String(), 0
}

var (
	quietMachine  = check.Machine{Load: 0, TopProc: "idle-proc", TopCPU: 1, Orphans: 2}
	loadedMachine = check.Machine{Load: 100000, TopProc: "busy-proc", TopCPU: 99, Orphans: 3}
)

func TestPreflight_FullPrintsMachineLinesBeforeTheRun(t *testing.T) {
	repo := checkRepo(t, `{"test":"true"}`)
	out, code := runCheckMachine(t, quietMachine, repo, "--full")
	if code != 0 || !strings.HasPrefix(out, "load average 0.00, top process idle-proc (1% CPU), 2 orphan fixture processes\n") {
		t.Errorf("exit %d; want machine line first\n%s", code, out)
	}
	if out, _ := runCheckMachine(t, quietMachine, repo, "--staged"); strings.Contains(out, "load average") {
		t.Errorf("non-full run printed a preflight\n%s", out)
	}
}

func TestPreflight_LoadWarnsAndRunsOn(t *testing.T) {
	repo := checkRepo(t, `{"test":"true"}`)
	out, code := runCheckMachine(t, loadedMachine, repo, "--full")
	if code != 0 || !strings.Contains(out, "warning: machine is loaded") || !strings.Contains(out, "test") {
		t.Errorf("exit %d; want warning and a normal run\n%s", code, out)
	}
}

func TestRequireQuiet_LoadedMachineStopsBeforeAnyKind(t *testing.T) {
	repo := checkRepo(t, `{"test":"touch ran"}`)
	out, code := runCheckMachine(t, loadedMachine, repo, "--full", "--require-quiet")
	if code != 2 || !strings.Contains(out, "machine is loaded") || !strings.Contains(out, "busy-proc") {
		t.Errorf("exit %d; want exit 2 naming the load\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(repo, "ran")); err == nil {
		t.Error("a kind ran despite --require-quiet")
	}
	if out, code := runCheckMachine(t, quietMachine, repo, "--full", "--require-quiet"); code != 0 {
		t.Errorf("quiet machine: exit %d\n%s", code, out)
	}
}

func TestRequireQuiet_WithoutFullIsAUsageError(t *testing.T) {
	for _, c := range []struct {
		name string
		args []string
	}{
		{"alone", nil},
		{"staged", []string{"--staged"}},
		{"since", []string{"--since", "HEAD"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			repo := checkRepo(t, `{"test":"touch ran"}`)
			testutil.WriteFile(t, repo, "new.txt", "new")
			testutil.MustGitExported(t, repo, "add", "new.txt")
			out, code := runCheckMachine(t, quietMachine, repo, append(c.args, "--require-quiet")...)
			if code != 2 || !strings.Contains(out, "check: --require-quiet needs --full") {
				t.Errorf("exit %d; want exit 2 naming --full\n%s", code, out)
			}
			if _, err := os.Stat(filepath.Join(repo, "ran")); err == nil {
				t.Error("a kind ran despite the usage error")
			}
		})
	}
}

func TestCheck_Limits(t *testing.T) {
	for _, c := range []struct{ name, limits, key string }{
		{"bad duration", `"suite":"fast"`, "suite"},
		{"unknown key", `"speed":"1s"`, "speed"},
	} {
		repo := checkRepo(t, `{"test":{"full":"true","limits":{`+c.limits+`}}}`)
		out, code := runCheckCmd(t, repo, "--full", "--kind", "test")
		if code != 2 || !strings.Contains(out, c.key) {
			t.Errorf("%s: code %d, out %q; want exit 2 naming %q", c.name, code, out, c.key)
		}
	}
	repo := checkRepo(t, `{"test":{"full":"true","limits":{"suite":"4m","slow":"20s","hang":"60s"}}}`)
	if out, code := runCheckCmd(t, repo, "--full", "--kind", "test"); code != 0 {
		t.Errorf("valid limits: code %d, out %q", code, out)
	}
}

func TestCheck_Always(t *testing.T) {
	repo := checkRepo(t, `{"test":{"changed":"true","full":"true","always":["touch $PWD/../marker-$(basename $PWD)"]}}`)
	marker := filepath.Join(filepath.Dir(repo), "marker-"+filepath.Base(repo))
	testutil.WriteFile(t, repo, "a.txt", "x")
	if out, code := runCheckCmd(t, repo, "--kind", "test"); code != 0 {
		t.Fatalf("changed run: code %d, out %q", code, out)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("always did not run on a changed run: %v", err)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if out, code := runCheckCmd(t, repo, "--full", "--kind", "test"); code != 0 {
		t.Fatalf("full run: code %d, out %q", code, out)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("always ran on a --full run")
	}
	bad := checkRepo(t, `{"test":{"full":"true","always":"x"}}`)
	if out, code := runCheckCmd(t, bad, "--kind", "test"); code != 2 || !strings.Contains(out, "always") {
		t.Errorf("string always: code %d, out %q; want exit 2 naming always", code, out)
	}
}

func TestCheck_AlwaysFilesGlobs(t *testing.T) {
	repo := checkRepo(t, `{"test":{"changed":"true","full":"true","always":[{"command":"touch $PWD/../glob-$(basename $PWD)","files":["**/*.go"]}]}}`)
	marker := filepath.Join(filepath.Dir(repo), "glob-"+filepath.Base(repo))
	ran := func() bool { _, err := os.Stat(marker); return err == nil }

	testutil.WriteFile(t, repo, "docs/a.md", "x")
	if out, code := runCheckCmd(t, repo, "--kind", "test"); code != 0 || ran() {
		t.Fatalf("docs-only: code %d, ran %v, out %q; want the entry skipped", code, ran(), out)
	}
	testutil.WriteFile(t, repo, "pkg/b.go", "package pkg\n")
	if out, code := runCheckCmd(t, repo, "--kind", "test"); code != 0 || !ran() {
		t.Fatalf("go change: code %d, ran %v, out %q; want the entry run", code, ran(), out)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if out, code := runCheckCmd(t, repo, "--full", "--kind", "test"); code != 0 || ran() {
		t.Errorf("full: code %d, ran %v, out %q; want the entry skipped", code, ran(), out)
	}
	for _, bad := range []string{`{"command":"x"}`, `{"files":["a"]}`, `{"command":"x","files":[]}`} {
		r := checkRepo(t, `{"test":{"full":"true","always":[`+bad+`]}}`)
		if out, code := runCheckCmd(t, r, "--kind", "test"); code != 2 || !strings.Contains(out, "always") {
			t.Errorf("%s: code %d, out %q; want exit 2 naming always", bad, code, out)
		}
	}
}

func TestCheck_ConfiguredTestKindAlsoFromLinkedWorktree(t *testing.T) {
	repo, wt := testutil.TempRepoWithLinkedWorktree(t, "feature")
	for _, dir := range []string{repo, wt} {
		testutil.Mkdir(t, filepath.Join(dir, ".gx"))
		testutil.WriteFile(t, dir, ".gx/checks.json", `{"test":"echo ran in $(basename $PWD)"}`)
		out, code := runCheckCmd(t, dir, "--kind", "test")
		if code != 0 || !strings.Contains(out, "pass  test") {
			t.Fatalf("%s: exit %d\n%s", dir, code, out)
		}
		if got := logOf(t, out, "test"); !strings.Contains(got, "ran in "+filepath.Base(dir)) {
			t.Errorf("%s: log = %q", dir, got)
		}
	}
}

func TestCheck_OffReadsSkip(t *testing.T) {
	repo := checkRepo(t, `{"lint":false,"test":"true"}`)
	testutil.WriteFile(t, repo, "a.txt", "a\n")
	out, code := runCheckCmd(t, repo)
	if code != 0 || !strings.Contains(out, "skip  lint       off") {
		t.Fatalf("exit %d\n%s", code, out)
	}
}

func TestCheck_FilesPlaceholderSelection(t *testing.T) {
	repo := checkRepo(t, `{"format":"echo {files}"}`)
	testutil.WriteFile(t, repo, "a.txt", "a\n")
	testutil.WriteFile(t, repo, "b.txt", "b\n")
	testutil.CommitAll(t, repo, "ab")
	testutil.WriteFile(t, repo, "a.txt", "a2\n")
	testutil.WriteFile(t, repo, "c.txt", "c\n")

	out, code := runCheckCmd(t, repo, "--kind", "format")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if got := logOf(t, out, "format"); got != "a.txt c.txt\n" {
		t.Errorf("changed run log = %q", got)
	}

	out, _ = runCheckCmd(t, repo, "--kind", "format", "--full")
	got := logOf(t, out, "format")
	for _, f := range []string{".gx/checks.json", "a.txt", "b.txt"} {
		if !strings.Contains(got, f) {
			t.Errorf("full run log lacks %s: %q", f, got)
		}
	}
	if strings.Contains(got, "c.txt") {
		t.Errorf("full run lists the untracked c.txt: %q", got)
	}
}

func TestCheck_ChangedPairMissingSkipsUntilFull(t *testing.T) {
	repo := checkRepo(t, `{"test":{"full":"echo full"}}`)
	testutil.WriteFile(t, repo, "a.txt", "a\n")
	out, code := runCheckCmd(t, repo, "--kind", "test")
	if code != 3 || !strings.Contains(out, "skip  test") {
		t.Fatalf("changed run: exit %d\n%s", code, out)
	}
	out, code = runCheckCmd(t, repo, "--kind", "test", "--full")
	if code != 0 || logOf(t, out, "test") != "full\n" {
		t.Fatalf("full run: exit %d\n%s", code, out)
	}
}

func TestCheck_ProjectJSONFallbackAndRepoFileWins(t *testing.T) {
	repo := testutil.TempRepo(t)
	projectDir := cmdtest.RegisterWithTrunk(t, repo, "main")
	testutil.WriteFile(t, projectDir, "project.json",
		`{"name":"p","repo":"`+repo+`","trunk":"main","checks":{"test":"echo from-project"}}`)

	out, code := runCheckCmd(t, repo, "--full", "--kind", "test")
	if code != 0 || logOf(t, out, "test") != "from-project\n" {
		t.Fatalf("fallback: exit %d\n%s", code, out)
	}

	testutil.Mkdir(t, filepath.Join(repo, ".gx"))
	testutil.WriteFile(t, repo, ".gx/checks.json", `{"test":"echo from-repo"}`)
	out, code = runCheckCmd(t, repo, "--full", "--kind", "test")
	if code != 0 || logOf(t, out, "test") != "from-repo\n" {
		t.Fatalf("repo file: exit %d\n%s", code, out)
	}
}

func TestCheck_SinceAndKind(t *testing.T) {
	repo := checkRepo(t, `{"format":"echo {files}","lint":"echo lint"}`)
	testutil.WriteFile(t, repo, "a.txt", "a\n")
	testutil.CommitAll(t, repo, "a")
	testutil.WriteFile(t, repo, "b.txt", "b\n")
	testutil.CommitAll(t, repo, "b")

	out, code := runCheckCmd(t, repo, "--since", "HEAD~1", "--kind", "format")
	if code != 0 || logOf(t, out, "format") != "b.txt\n" {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if strings.Contains(out, "lint") {
		t.Errorf("--kind format printed a lint line:\n%s", out)
	}
}

func TestCheck_TicketBranchDefaultsToSinceEpicBase(t *testing.T) {
	repo := checkRepo(t, `{"format":"echo {files}"}`)
	testutil.MustGitExported(t, repo, "branch", "epicx")
	testutil.MustGitExported(t, repo, "checkout", "-b", "ralph-loop/epicx-item-07")
	testutil.WriteFile(t, repo, "a.txt", "a\n")
	testutil.CommitAll(t, repo, "wip")

	out, code := runCheckCmd(t, repo, "--kind", "format")
	if code != 0 || logOf(t, out, "format") != "a.txt\n" {
		t.Fatalf("clean ticket worktree ahead of base: exit %d\n%s", code, out)
	}

	testutil.WriteFile(t, repo, "b.txt", "b\n")
	out, code = runCheckCmd(t, repo, "--kind", "format")
	if code != 0 || logOf(t, out, "format") != "b.txt\n" {
		t.Fatalf("dirty tree keeps the changed-files default: exit %d\n%s", code, out)
	}
}

func TestCheck_LegacyNestedTicketBranchDefaultsToSinceEpicBase(t *testing.T) {
	repo := checkRepo(t, `{"format":"echo {files}"}`)
	testutil.MustGitExported(t, repo, "branch", "epicx")
	testutil.MustGitExported(t, repo, "checkout", "-b", "ralph-loop/epicx/iter-07")
	testutil.WriteFile(t, repo, "a.txt", "a\n")
	testutil.CommitAll(t, repo, "wip")

	out, code := runCheckCmd(t, repo, "--kind", "format")
	if code != 0 || logOf(t, out, "format") != "a.txt\n" {
		t.Fatalf("clean legacy ticket worktree ahead of base: exit %d\n%s", code, out)
	}
}

func TestCheck_FailureShowsSummaryLogAndLast20Lines(t *testing.T) {
	repo := checkRepo(t, `{"test":"seq 1 30; exit 1","lint":"no-such-tool-xyz"}`)
	testutil.WriteFile(t, repo, "a.txt", "a\n")
	out, code := runCheckCmd(t, repo)
	if code != 1 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	summary := strings.SplitN(out, "\n", 2)[0]
	if !strings.HasSuffix(summary, "summary.txt") {
		t.Errorf("first line = %q", summary)
	}
	for _, want := range []string{"fail  lint", "fail  test", "test log: " + filepath.Join(filepath.Dir(summary), "test.log"), "\n  11\n", "\n  30\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "\n  10\n") {
		t.Errorf("tail has more than 20 lines:\n%s", out)
	}
}

func TestCheck_ExitCodes(t *testing.T) {
	repo := checkRepo(t, `{"test":"true"}`)
	if out, code := runCheckCmd(t, repo); code != 3 || !strings.Contains(out, "no applicable checks") {
		t.Errorf("clean tree: exit %d\n%s", code, out)
	}
	if out, code := runCheckCmd(t, repo, "--full"); code != 0 {
		t.Errorf("full: exit %d\n%s", code, out)
	}
	if out, code := runCheckCmd(t, repo, "--kind", "bogus"); code != 2 {
		t.Errorf("unknown kind: exit %d\n%s", code, out)
	}
	if out, code := runCheckCmd(t, repo, "--staged", "--full"); code != 2 {
		t.Errorf("exclusive flags: exit %d\n%s", code, out)
	}
	if out, code := runCheckCmd(t, repo, "--since", "no-such-ref"); code != 2 {
		t.Errorf("bad ref: exit %d\n%s", code, out)
	}
	if out, code := runCheckCmd(t, t.TempDir(), "--full"); code != 2 {
		t.Errorf("not a repo: exit %d\n%s", code, out)
	}
	testutil.WriteFile(t, repo, ".gx/checks.json", `{not json`)
	out, code := runCheckCmd(t, repo, "--full")
	if code != 2 || strings.Count(strings.TrimRight(out, "\n"), "\n") != 0 {
		t.Errorf("invalid JSON: exit %d, want one line\n%s", code, out)
	}
	testutil.WriteFile(t, repo, ".gx/checks.json", `{"build":"true"}`)
	if out, code = runCheckCmd(t, repo, "--full"); code != 2 || !strings.Contains(out, "build") {
		t.Errorf("unknown config kind: exit %d\n%s", code, out)
	}
}

func TestCheck_FormatFinishesBeforeLintAndOutputOrderIsFixed(t *testing.T) {
	stamps := t.TempDir()
	repo := checkRepo(t, `{
		"test": "true",
		"typecheck": "true",
		"lint": "test -f `+stamps+`/format.done",
		"format": "sleep 0.3 && touch `+stamps+`/format.done"
	}`)
	testutil.WriteFile(t, repo, "a.txt", "a\n")
	out, code := runCheckCmd(t, repo)
	if code != 0 {
		t.Fatalf("lint ran before format finished: exit %d\n%s", code, out)
	}
	last := -1
	for _, kind := range []string{"format", "lint", "typecheck", "test"} {
		i := strings.Index(out, "pass  "+kind)
		if i <= last {
			t.Errorf("%s out of order:\n%s", kind, out)
		}
		last = i
	}
}

func TestCheck_SummaryFileSurvivesDiscardedOutput(t *testing.T) {
	repo := checkRepo(t, `{"test":"true"}`)
	testutil.WriteFile(t, repo, "a.txt", "a\n")
	out, _ := runCheckCmd(t, repo)
	summary := strings.SplitN(out, "\n", 2)[0]
	data, err := os.ReadFile(summary)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != out {
		t.Errorf("summary file differs from output:\n%s\n--\n%s", data, out)
	}
}
