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

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/testutil"
)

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

// Large: a unit test cannot see the real base checkout runs that decide each verdict.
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

func fixed(src string) func(string) string { return func(string) string { return src } }

// Large: a unit test cannot see a real sort run with no base verdict exit as no verdict.
func TestBrief_SortFailureWithoutAVerdict(t *testing.T) {
	t.Parallel()
	repo := sortRepo(t, stableTest, failingTest)
	// The package is new on the branch.
	testutil.WriteFile(t, repo, "new/n_test.go", failingTest)
	for _, tc := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"new directory", []string{"-C", "new", "sort-failure", "TestStable"}, 0, "not on base: TestStable (branch 0/3 passed)\n"},
		// The commit before main's tip has no sub/ at all.
		{"base flag", []string{"sort-failure", "--base", "main~1", "TestStable", "./sub"}, 0, "not on base: "},
		{"no such test", []string{"sort-failure", "TestNope", "./sub"}, 1, "brief: TestNope: zero tests ran on the branch\n"},
		{"no such subtest", []string{"sort-failure", "TestStable/nope", "./sub"}, 1, "zero tests ran on the branch"},
		{"no such package", []string{"sort-failure", "TestStable", "./nope"}, 1, "zero tests ran on the branch"},
		{"bad ref", []string{"sort-failure", "--base", "nope", "TestStable", "./sub"}, 2, "brief: no merge base of nope and HEAD"},
		{"no test", []string{"sort-failure"}, 2, "brief: sort-failure takes a test name and at most one package"},
		{"extra arg", []string{"sort-failure", "TestStable", "./sub", "./new"}, 2, "at most one package"},
	} {
		out, code := runBriefCmd(t, repo, tc.args...)
		if code != tc.code || !strings.Contains(out, tc.want) {
			t.Errorf("%s: exit = %d, want %d and %q in:\n%s", tc.name, code, tc.code, tc.want, out)
		}
		assertOnlyOwnWorktree(t, repo)
	}
}

// Large: a unit test cannot see the open follow-ups printed after a real sort run.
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
