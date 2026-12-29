package brief

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/testutil"
)

func TestClassifyZeroRun(t *testing.T) {
	t.Parallel()
	buildFailed := brief.Outcome{Failures: []brief.Unit{{Kind: brief.KindBuildFailed}}}
	parentOnly := brief.Outcome{Tests: []string{"example.com/s.TestStable"}}
	for _, tc := range []struct {
		name, log, test string
		outcome         brief.Outcome
		want            zeroRun
	}{
		{name: "directory not found", log: "stat x: directory not found", want: zeroNoPackage},
		{name: "matched no packages", log: `"./x/..." matched no packages`, want: zeroNoPackage},
		{name: "no Go files", log: "no Go files in /x", want: zeroNoPackage},
		{name: "no test files", log: "? p [no test files]", want: zeroNoPackage},
		{name: "cannot find package", log: `cannot find package "p"`, want: zeroNoPackage},
		{name: "no required module", log: "no required module provides package p", want: zeroNoPackage},
		{name: "missing package that did not build", log: "stat x: directory not found", outcome: buildFailed, want: zeroNoPackage},
		{name: "did not build", outcome: buildFailed, want: zeroNotBuilt},
		{name: "skipped", log: "no tests to run", outcome: brief.Outcome{Skipped: 1}, want: zeroSkipped},
		{name: "no tests to run", log: "testing: warning: no tests to run", want: zeroNoMatch},
		{name: "subtest whose parent ran", test: "TestStable/none", outcome: parentOnly, want: zeroNoMatch},
		{name: "unknown", log: "exit status 1", want: zeroUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			test := tc.test
			if test == "" {
				test = "TestStable"
			}
			if got := classifyZeroRun(tc.log, tc.outcome, test); got != tc.want {
				t.Errorf("classifyZeroRun = %d, want %d", got, tc.want)
			}
		})
	}
}

// oddRunsFail is a TestStable that fails on its first run and every second run
// after it, counted in the file at counter.
func oddRunsFail(counter string) string {
	return fmt.Sprintf(`package sub

import (
	"os"
	"testing"
)

func TestStable(t *testing.T) {
	seen, _ := os.ReadFile(%[1]q)
	os.WriteFile(%[1]q, append(seen, 'x'), 0o644)
	if len(seen)%%2 == 0 {
		t.Fatal("odd run")
	}
}
`, counter)
}

// sortRepo returns a repo on a branch holding branchTest in sub/, with baseTest
// committed on main where the branch left it.
func sortRepo(t *testing.T, baseTest, branchTest string) string {
	t.Helper()
	repo := testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, repo, "sub/a_test.go", baseTest)
	testutil.CommitAll(t, repo, "base")
	testutil.MustGitExported(t, repo, "checkout", "-b", "feature")
	testutil.WriteFile(t, repo, "sub/a_test.go", branchTest)
	return repo
}

// Large: a failure could get the wrong verdict (flake, branch only, base too), which needs real runs in two git checkouts.
func TestBrief_SortFailureVerdicts(t *testing.T) {
	t.Parallel()
	// The subtests share the env of this test, so it must outlive each of them.
	cmdtest.EnvFor(t)
	for _, tc := range []struct {
		name         string
		base, branch func(counter string) string
		want         string
	}{
		{"flake", fixed(stableTest), oddRunsFail,
			"flake: TestStable (branch 1/3 passed)"},
		{"passes", fixed(failingTest), fixed(stableTest),
			"flake: TestStable (branch 3/3 passed)"},
		{"branch only", fixed(stableTest), fixed(failingTest),
			"fails on branch only: TestStable (branch 0/3 passed, base 3/3 passed)"},
		{"base too", fixed(failingTest), fixed(failingTest),
			"fails on base too: TestStable (branch 0/3 passed, base 0/3 passed)"},
		{"flake on base", oddRunsFail, fixed(failingTest),
			"flake on base: TestStable (branch 0/3 passed, base 1/3 passed)"},
		{"new test", fixed("package sub\n"), fixed(failingTest),
			"not on base: TestStable (branch 0/3 passed)"},
		{"base does not build", fixed("package sub\n\nfunc broken(\n"), fixed(failingTest),
			"not on base: TestStable (branch 0/3 passed)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			counter := filepath.Join(t.TempDir(), "runs")
			repo := sortRepo(t, tc.base(counter), tc.branch(counter))

			out, code := runBriefCmd(t, repo, "sort-failure", "TestStable", "./sub")

			if code != 0 || !strings.HasPrefix(out, tc.want+"\n") || strings.Count(out, "\n") != 2 {
				t.Fatalf("exit = %d, want 0, %q and a log path, out:\n%s", code, tc.want, out)
			}
			if _, err := os.Stat(lastLine(out)); err != nil {
				t.Errorf("last line is not a log: %v\n%s", err, out)
			}
			assertOnlyOwnWorktree(t, repo)
		})
	}
}

// sleepingStable is a TestStable that takes 700ms; with failFirst the first run
// (counted in the file at counter) also fails.
func sleepingStable(counter string, failFirst bool) string {
	return fmt.Sprintf(`package sub

import (
	"os"
	"testing"
	"time"
)

func TestStable(t *testing.T) {
	seen, _ := os.ReadFile(%[1]q)
	os.WriteFile(%[1]q, append(seen, 'x'), 0o644)
	<-time.After(700 * time.Millisecond)
	if %[2]t && len(seen) == 0 {
		t.Fatal("first run")
	}
}
`, counter, failFirst)
}

// Large: a test over its limit could be called a flake, which needs real go test timings.
func TestBrief_SortFailureSlowVerdict(t *testing.T) {
	t.Parallel()
	cmdtest.EnvFor(t)
	for _, tc := range []struct {
		name      string
		failFirst bool
		limit     time.Duration
		want      string
	}{
		{"slow", false, 300 * time.Millisecond, "slow: TestStable (branch 3/3 passed, slowest 0.7s, over the 300ms limit)\n"},
		{"mixed", true, 300 * time.Millisecond, "flake: TestStable (branch 2/3 passed)\n"},
		{"no limit", false, 0, "flake: TestStable (branch 3/3 passed)\n"},
		{"under the limit", false, time.Minute, "flake: TestStable (branch 3/3 passed)\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			counter := filepath.Join(t.TempDir(), "runs")
			repo := sortRepo(t, stableTest, sleepingStable(counter, tc.failFirst))
			var out bytes.Buffer
			d := Deps{
				Env:       cmdbase.Env{Stdout: &out, Stderr: &out, Getwd: func() (string, error) { return repo, nil }, Env: cmdtest.EnvFor(t)},
				SlowLimit: func(string) time.Duration { return tc.limit },
			}

			err := cmdtest.Run(t, d.Env, []string{"brief", "sort-failure", "TestStable", "./sub"}, New(d))

			if err != nil || !strings.HasPrefix(out.String(), tc.want) || strings.Count(out.String(), "\n") != 2 {
				t.Fatalf("err = %v, want exit 0 and %q and a log path, out:\n%s", err, tc.want, out.String())
			}
			assertOnlyOwnWorktree(t, repo)
		})
	}
}

func fixed(src string) func(string) string { return func(string) string { return src } }

// Large: a sort that ran nothing could give a verdict or wrong exit code or leave a worktree; needs real git and go test.
func TestBrief_SortFailureWithoutAVerdict(t *testing.T) {
	t.Parallel()
	// The subtests share the env of this test, so it must outlive each of them.
	cmdtest.EnvFor(t)
	for _, tc := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"new directory", []string{"-C", "new", "sort-failure", "TestStable"}, 0, "not on base: TestStable (branch 0/3 passed)\n"},
		{"nested package under -C", []string{"-C", "parent", "sort-failure", "TestNested", "./sub"}, 0, "flake: TestNested (branch 3/3 passed)"},
		// The commit before main's tip has no sub/ at all.
		{"base flag", []string{"sort-failure", "--base", "main~1", "TestStable", "./sub"}, 0, "not on base: "},
		{"no such test", []string{"sort-failure", "TestNope", "./sub"}, 1, "brief: TestNope: zero tests ran on the branch: no test matched the name \"TestNope\"; use a test or subtest name such as TestX or TestX/sub, without a package prefix\n"},
		{"no such subtest", []string{"sort-failure", "TestStable/nope", "./sub"}, 1, "no test matched the name \"TestStable/nope\""},
		{"no such package", []string{"sort-failure", "TestStable", "./nope"}, 1, "package \"./nope\" matched no package with test files; it is passed to go test relative to the run directory, so -C changes it"},
		{"skipped test", []string{"sort-failure", "TestSkips", "./skip"}, 1, "TestSkips only skipped"},
		{"build failure", []string{"sort-failure", "TestStable", "./broken"}, 1, "package \"./broken\" did not build"},
		{"bad ref", []string{"sort-failure", "--base", "nope", "TestStable", "./sub"}, 2, "brief: no merge base of nope and HEAD"},
		{"no test", []string{"sort-failure"}, 2, "brief: sort-failure takes a test name and at most one package"},
		{"extra arg", []string{"sort-failure", "TestStable", "./sub", "./new"}, 2, "at most one package"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo := sortRepo(t, stableTest, failingTest)
			// The package is new on the branch.
			testutil.WriteFile(t, repo, "new/n_test.go", failingTest)
			testutil.WriteFile(t, repo, "parent/sub/n_test.go", "package sub\n\nimport \"testing\"\n\nfunc TestNested(t *testing.T) {}\n")
			testutil.WriteFile(t, repo, "skip/s_test.go", "package skip\n\nimport \"testing\"\n\nfunc TestSkips(t *testing.T) { t.Skip(\"no\") }\n")
			testutil.WriteFile(t, repo, "broken/b_test.go", "package broken\n\nimport \"testing\"\n\nfunc TestStable(t *testing.T) { var x int = \"s\"; _ = x }\n")

			out, code := runBriefCmd(t, repo, tc.args...)
			if code != tc.code || !strings.Contains(out, tc.want) {
				t.Errorf("exit = %d, want %d and %q in:\n%s", code, tc.code, tc.want, out)
			}
			assertOnlyOwnWorktree(t, repo)
		})
	}
}

// Large: a sort that ends in an error could hide the known follow-up, which needs a real git repo and ticket store.
func TestBrief_SortFailurePrintsOpenFollowUps(t *testing.T) {
	t.Parallel()
	repo := sortRepo(t, stableTest, stableTest)
	project := cmdtest.AddProject(t, cmdtest.IsolateTicketStore(t), "mine", repo)
	testutil.EnsureEpicTicketMD(t, filepath.Join(project, "follow-ups"))
	testutil.WriteFile(t, project, "follow-ups/issues/07-x.md",
		"---\nid: \"07\"\nstatus: draft\ntype: research\n---\n\n# 07 — Flaky one\n\n## Problem\n\nTestStable flakes.\n")

	out, code := runBriefCmd(t, repo, "sort-failure", "TestStable/sub", "./sub")

	const hit = "known follow-up: mine:follow-ups/07  Flaky one\n"
	if code != 1 || !strings.HasPrefix(out, hit+"brief: TestStable/sub: zero tests ran") {
		t.Errorf("exit = %d, want 1 and %q first, out:\n%s", code, hit, out)
	}
}

func TestBrief_SortFailurePrintsOpenTestHealthTickets(t *testing.T) {
	t.Parallel()
	repo := sortRepo(t, stableTest, stableTest)
	project := cmdtest.AddProject(t, cmdtest.IsolateTicketStore(t), "mine", repo)
	for _, e := range []string{"follow-ups", "test-health"} {
		testutil.EnsureEpicTicketMD(t, filepath.Join(project, e))
	}
	ticket := func(id, status, title string) string {
		return "---\nid: \"" + id + "\"\nstatus: " + status + "\ntype: research\n---\n\n# " + id + " — " + title + "\n\n## Problem\n\nx\n"
	}
	testutil.WriteFile(t, project, "test-health/issues/60-a.md", ticket("60", "open", "TestStable flakes"))
	testutil.WriteFile(t, project, "test-health/issues/61-b.md", ticket("61", "done", "TestStable old"))
	testutil.WriteFile(t, project, "test-health/issues/62-c.md", ticket("62", "open", "Other thing"))
	testutil.WriteFile(t, project, "follow-ups/issues/07-x.md", ticket("07", "draft", "TestStable also"))
	testutil.WriteFile(t, project, "follow-ups/issues/08-y.md",
		ticket("08", "draft", "Listed in evidence")+"\n## Evidence\n\n- TestStable failed\n")

	out, code := runBriefCmd(t, repo, "sort-failure", "TestStable/sub", "./sub")

	const want = "known follow-up: mine:follow-ups/07  TestStable also\n" +
		"known follow-up: mine:follow-ups/08  Listed in evidence\n" +
		"known follow-up: mine:test-health/60  TestStable flakes\n" +
		"brief: TestStable/sub: zero tests ran"
	if code != 1 || !strings.HasPrefix(out, want) || strings.Count(out, "known follow-up:") != 3 {
		t.Errorf("exit = %d, want 1 and %q first, out:\n%s", code, want, out)
	}
}

func TestBrief_SortFailureInterruptGivesNoVerdict(t *testing.T) {
	t.Parallel()
	started := filepath.Join(t.TempDir(), "started")
	repo := sortRepo(t, stableTest, fmt.Sprintf(`package sub

import (
	"os"
	"testing"
	"time"
)

func TestStable(t *testing.T) {
	os.WriteFile(%q, nil, 0o644)
	<-time.After(time.Minute)
}
`, started))
	signals := make(chan os.Signal, 1)
	var out bytes.Buffer
	d := Deps{
		Env:     cmdbase.Env{Stdout: &out, Stderr: &out, Getwd: func() (string, error) { return repo, nil }, Env: cmdtest.EnvFor(t)},
		Signals: func() (<-chan os.Signal, func()) { return signals, func() {} },
	}
	done := make(chan error, 1)
	go func() {
		done <- cmdtest.Run(t, d.Env, []string{"brief", "sort-failure", "TestStable", "./sub"}, New(d))
	}()
	testutil.WaitFor(t, 50*time.Second, "the test to start", func() bool {
		_, err := os.Stat(started)
		return err == nil
	})
	signals <- syscall.SIGTERM

	select {
	case err := <-done:
		var ee *cmdbase.ExitError
		if !errors.As(err, &ee) || ee.Code != 2 || out.String() != "brief: interrupted\n" {
			t.Errorf("err = %v, out:\n%s", err, out.String())
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the interrupted run did not return")
	}
}
