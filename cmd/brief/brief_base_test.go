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
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testutil"
)

const stableTest = "package sub\n\nimport \"testing\"\n\nfunc TestStable(t *testing.T) {}\n"

const failingTest = "package sub\n\nimport \"testing\"\n\nfunc TestStable(t *testing.T) { t.Fatal(\"broken\") }\n"

// baseRepo returns a repo checked out on a branch whose sub/ test fails, with
// baseTest committed where the branch left main, and main moved on since. It
// also returns the short hash of that merge base.
func baseRepo(t *testing.T, baseTest string) (repo, short string) {
	t.Helper()
	repo = testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, repo, "sub/a_test.go", baseTest)
	testutil.CommitAll(t, repo, "base")
	short = strings.TrimSpace(gitOutput(t, repo, "rev-parse", "--short", "HEAD"))
	testutil.MustGitExported(t, repo, "checkout", "-b", "feature")
	testutil.MustGitExported(t, repo, "checkout", "main")
	testutil.WriteFile(t, repo, "sub/a_test.go", failingTest+"// main\n")
	testutil.CommitAll(t, repo, "main moves on")
	testutil.MustGitExported(t, repo, "checkout", "feature")
	testutil.WriteFile(t, repo, "sub/a_test.go", failingTest+"// branch\n")
	testutil.CommitAll(t, repo, "branch breaks it")
	return repo, short
}

func gitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, _, err := git.Run(dir, os.Environ(), args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func assertOnlyOwnWorktree(t *testing.T, repo string) {
	t.Helper()
	list := gitOutput(t, repo, "worktree", "list", "--porcelain")
	if n := strings.Count(list, "worktree "); n != 1 {
		t.Errorf("%d worktrees left:\n%s", n, list)
	}
}

func TestBrief_BaseRunsOnMergeBase(t *testing.T) {
	t.Parallel()
	repo, short := baseRepo(t, stableTest)
	// Uncommitted changes stay out of the base run.
	testutil.WriteFile(t, repo, "sub/b_test.go", "package sub\n\nfunc broken(\n")

	out, code := runBriefCmd(t, repo, "-C", "sub", "go-test", "--base", "main", "-run", "^TestStable$", ".")

	if code != 0 || !strings.Contains(out, "PASS go-test: 1 test") {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
	if want := "base run: " + short + " (merge-base of main and HEAD)\n"; !strings.HasPrefix(out, want) {
		t.Errorf("out does not start with %q:\n%s", want, out)
	}
	if _, err := os.Stat(lastLine(out)); err != nil {
		t.Errorf("log gone: %v", err)
	}
	assertOnlyOwnWorktree(t, repo)
}

// Large: a base run could exit with the wrong code or leave its worktree behind, which needs real git worktrees.
func TestBrief_BaseFailuresExitCodes(t *testing.T) {
	t.Parallel()
	repo, _ := baseRepo(t, failingTest)
	testutil.WriteFile(t, repo, "new/n_test.go", stableTest)
	for _, tc := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"fails on base", []string{"go-test", "--base=main", "./sub"}, 1, "re-run only the failing tests: gx brief go-test --base main "},
		{"no such test", []string{"go-test", "--base", "main", "-run", "^TestNew$", "./sub"}, 1, "the test does not exist on the base"},
		{"bad ref", []string{"go-test", "--base", "nope", "./sub"}, 2, "brief: no merge base of nope and HEAD"},
		{"dir not on base", []string{"-C", "new", "go-test", "--base", "main", "."}, 2, "brief: new does not exist on the base"},
		{"no value", []string{"go-test", "--base"}, 2, "--base needs a ref"},
		{"tsc", []string{"tsc", "--base=main"}, 2, "--base works only with go-test, vitest and playwright"},
		{"conflicts", []string{"conflicts", "--base", "main"}, 2, "--base works only with"},
	} {
		out, code := runBriefCmd(t, repo, tc.args...)
		if code != tc.code || !strings.Contains(out, tc.want) {
			t.Errorf("%s: exit = %d, want %d and %q in:\n%s", tc.name, code, tc.code, tc.want, out)
		}
		assertOnlyOwnWorktree(t, repo)
	}
}

// Large: a new package could reach go test in the base checkout; needs real git worktrees and builds.
func TestBrief_BaseSkipsPackagesNewOnTheBranch(t *testing.T) {
	t.Parallel()
	repo, _ := baseRepo(t, stableTest)
	// The code under test is not written on the base, so this cannot compile there.
	testutil.WriteFile(t, repo, "new/n_test.go", "package sub\n\nimport \"testing\"\n\nfunc TestNew(t *testing.T) { added() }\n")
	const skipped = "brief: new on the branch, not run on the base: ./new\n"
	for _, tc := range []struct {
		name string
		args []string
		code int
		want []string // each once
	}{
		{"some missing", []string{"go-test", "--base", "main", "./sub", "./new"}, 0, []string{skipped, "PASS go-test: 1 test"}},
		{"repeat", []string{"go-test", "--base", "main", "--repeat", "2", "./sub", "./new"}, 0, []string{skipped}},
		{"all missing", []string{"go-test", "--base", "main", "./new"}, 1, []string{skipped}},
		{"all missing, after a flag value", []string{"go-test", "--base", "main", "-list", "X", "./new"}, 1, []string{skipped}},
		{"against runs it", []string{"go-test", "--against", "main", "./new"}, 1, []string{"build failed"}},
	} {
		out, code := runBriefCmd(t, repo, tc.args...)

		if code != tc.code || tc.name != "against runs it" && strings.Contains(out, "build failed") {
			t.Errorf("%s: exit = %d, want %d and no base build failure:\n%s", tc.name, code, tc.code, out)
		}
		for _, want := range tc.want {
			if strings.Count(out, want) != 1 {
				t.Errorf("%s: want %q once in:\n%s", tc.name, want, out)
			}
		}
		if strings.HasPrefix(tc.name, "all missing") && strings.Contains(out, "go-test:") {
			t.Errorf("%s: a run happened:\n%s", tc.name, out)
		}
		assertOnlyOwnWorktree(t, repo)
	}
}

// Large: a base run could miss a known follow-up or push the log path off the last line; needs a real checkout and run.
func TestBrief_BasePrintsOpenFollowUps(t *testing.T) {
	t.Parallel()
	repo, _ := baseRepo(t, stableTest)
	project := cmdtest.AddProject(t, cmdtest.IsolateTicketStore(t), "mine", repo)
	for epic, id := range map[string]string{"follow-ups": "07", "follow-ups-archived": "03"} {
		testutil.EnsureEpicTicketMD(t, filepath.Join(project, epic))
		testutil.WriteFile(t, project, epic+"/issues/"+id+"-x.md", fmt.Sprintf(
			"---\nid: %q\nstatus: draft\ntype: research\n---\n\n# %s — Flaky one\n\n## Problem\n\nTestStable flakes.\n", id, id))
	}
	const hit = "known follow-up: mine:follow-ups/07  Flaky one\n"

	out, code := runBriefCmd(t, repo, "go-test", "--base", "main", "-run", "^TestStable$", "./sub")
	if code != 0 || !strings.HasPrefix(out, hit) || !strings.Contains(out, "PASS go-test") {
		t.Errorf("named: exit = %d, out:\n%s", code, out)
	}
	if strings.Contains(out, "follow-ups-archived") {
		t.Errorf("an archived follow-up was printed:\n%s", out)
	}

	// With no name in -run, the failed tests are searched after the run, and the
	// log path stays last.
	testutil.MustGitExported(t, repo, "branch", "broken", "main")
	testutil.MustGitExported(t, repo, "checkout", "-B", "feature", "broken")
	out, code = runBriefCmd(t, repo, "go-test", "--base", "main", "./sub")
	if code != 1 || strings.Count(out, hit) != 1 {
		t.Errorf("unnamed: exit = %d, out:\n%s", code, out)
	}
	if _, err := os.Stat(lastLine(out)); err != nil {
		t.Errorf("last line is not the log: %v\n%s", err, out)
	}
}

func TestBrief_BasePrintsReadyTicketOfPromotedFollowUp(t *testing.T) {
	t.Parallel()
	repo, _ := baseRepo(t, stableTest)
	project := cmdtest.AddProject(t, cmdtest.IsolateTicketStore(t), "mine", repo)
	for _, epic := range []string{"follow-ups-archived", "ready"} {
		testutil.EnsureEpicTicketMD(t, filepath.Join(project, epic))
	}
	testutil.WriteFile(t, project, "follow-ups-archived/issues/10-x.md",
		"---\nid: \"10\"\nstatus: cancelled\ntype: research\noriginal_address: [\"mine:follow-ups/10\"]\n---\n\n# 10 — Flaky one\n\n## Problem\n\nTestStable flakes.\n\n## Resolution\n\n- reason: promoted\n")
	testutil.WriteFile(t, project, "ready/issues/01-fix.md",
		"---\nid: \"01\"\nstatus: open\ntype: implement\noriginal_address: [\"mine:follow-ups/10\"]\n---\n\n# Fix the flake\n")

	out, code := runBriefCmd(t, repo, "go-test", "--base", "main", "-run", "^TestStable$", "./sub")
	const hit = "known follow-up: mine:ready/01  Fix the flake\n"
	if code != 0 || !strings.HasPrefix(out, hit) {
		t.Errorf("exit = %d, want the ready ticket first in:\n%s", code, out)
	}
}

// Large: a split follow-up could label every ticket made from it; needs a real checkout and run.
func TestBrief_BasePrintsOnlyTheMadeTicketThatListsTheFlow(t *testing.T) {
	t.Parallel()
	fakePnpm(t)
	repo := nodeBaseRepo(t)
	project := cmdtest.AddProject(t, cmdtest.IsolateTicketStore(t), "mine", repo)
	for _, epic := range []string{"follow-ups-archived", "ready"} {
		testutil.EnsureEpicTicketMD(t, filepath.Join(project, epic))
	}
	testutil.WriteFile(t, project, "follow-ups-archived/issues/10-x.md",
		"---\nid: \"10\"\nstatus: cancelled\ntype: research\noriginal_address: [\"mine:follow-ups/10\"]\n---\n\n# 10 — Flaky flows\n\n## Problem\n\nFlows 88 and 99 flake.\n\n## Resolution\n\n- reason: promoted\n")
	for id, flow := range map[string]string{"01": "88", "02": "99"} {
		testutil.WriteFile(t, project, "ready/issues/"+id+"-fix.md", fmt.Sprintf(
			"---\nid: %q\nstatus: open\ntype: implement\noriginal_address: [\"mine:follow-ups/10\"]\n---\n\n# Fix part %s\n\n## What to build\n\nMake flow %s wait.\n", id, id, flow))
	}

	out, code := runBriefCmd(t, repo, "playwright", "--base", "main", "a.e2e.ts", "-g", "88. Phone")
	const hit = "known follow-up: mine:ready/01  Fix part 01\n"
	if code != 0 || !strings.HasPrefix(out, hit) || strings.Count(out, "known follow-up:") != 1 {
		t.Errorf("exit = %d, want only ready/01 in:\n%s", code, out)
	}
}

// Large: each repeat could make its own checkout, run in the branch, or leak it, which needs real git worktrees.
func TestBrief_BaseRepeatUsesOneWorktree(t *testing.T) {
	t.Parallel()
	seen := filepath.Join(t.TempDir(), "dirs")
	repo, short := baseRepo(t, fmt.Sprintf(`package sub

import (
	"os"
	"testing"
)

func TestStable(t *testing.T) {
	dir, _ := os.Getwd()
	f, err := os.OpenFile(%q, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	f.WriteString(dir + "\n")
}
`, seen))

	out, code := runBriefCmd(t, repo, "go-test", "--base", "main", "--repeat", "3", "-count=1", "./sub")

	if code != 0 || !strings.Contains(out, "3 runs: 3 passed, 0 failed") || strings.Count(out, "base run: "+short) != 1 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
	data, err := os.ReadFile(seen)
	if err != nil {
		t.Fatal(err)
	}
	dirs := strings.Fields(string(data))
	if len(dirs) != 3 || dirs[0] != dirs[1] || dirs[0] != dirs[2] || strings.HasPrefix(dirs[0], repo) {
		t.Errorf("run dirs = %v", dirs)
	}
	assertOnlyOwnWorktree(t, repo)

	out, code = runBriefCmd(t, repo, "go-test", "--base", "main", "--repeat", "2", "-run", "^TestNew$", "./sub")
	if code != 1 || strings.Count(out, "the test does not exist on the base") != 1 {
		t.Errorf("no match: exit = %d, out:\n%s", code, out)
	}
}

// Large: the rerun line could drop the base ref and re-run on the branch, which needs the log of a real base run.
func TestBrief_FailuresRerunLineKeepsTheBaseRef(t *testing.T) {
	t.Parallel()
	repo, _ := baseRepo(t, failingTest)
	for _, flag := range []string{"--base", "--against"} {
		runOut, code := runBriefCmd(t, repo, "go-test", flag, "main", "./sub")
		if code != 1 {
			t.Fatalf("%s: run exit = %d, out:\n%s", flag, code, runOut)
		}
		out, _ := runBriefCmd(t, repo, "failures", lastLine(runOut), "TestStable")
		if want := "re-run only the failing tests: gx brief go-test " + flag + " main "; !strings.Contains(out, want) {
			t.Errorf("%s: want %q in:\n%s", flag, want, out)
		}
	}
}

func TestBrief_BaseInterruptRemovesWorktree(t *testing.T) {
	t.Parallel()
	started := filepath.Join(t.TempDir(), "started")
	repo, _ := baseRepo(t, fmt.Sprintf(`package sub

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
		done <- cmdtest.Run(t, d.Env, []string{"brief", "go-test", "--base", "main", "./sub"}, New(d))
	}()
	testutil.WaitFor(t, 50*time.Second, "the base test to start", func() bool {
		_, err := os.Stat(started)
		return err == nil
	})
	signals <- syscall.SIGTERM

	select {
	case err := <-done:
		var ee *cmdbase.ExitError
		if !errors.As(err, &ee) || ee.Code != 1 {
			t.Errorf("err = %v, out:\n%s", err, out.String())
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the interrupted run did not return")
	}
	assertOnlyOwnWorktree(t, repo)
}
