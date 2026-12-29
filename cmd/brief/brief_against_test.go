package brief

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
)

const oldCode = "package sub\n\nfunc Value() int { return 1 }\n"

// valueTest is a test file with one test that wants Value to return 2.
func valueTest(name string) string {
	return "package sub\n\nimport \"testing\"\n\nfunc " + name + "(t *testing.T) {\n" +
		"\tif Value() != 2 {\n\t\tt.Fatal(\"old value\")\n\t}\n}\n"
}

// fixedRepo returns a repo whose branch fixed Value in a commit, so only the
// base still returns the old value.
func fixedRepo(t *testing.T) string {
	t.Helper()
	repo := testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, repo, "sub/a.go", oldCode)
	testutil.WriteFile(t, repo, "sub/a_test.go", stableTest)
	testutil.CommitAll(t, repo, "base")
	testutil.MustGitExported(t, repo, "checkout", "-b", "feature")
	testutil.WriteFile(t, repo, "sub/a.go", strings.Replace(oldCode, "1", "2", 1))
	testutil.CommitAll(t, repo, "fix")
	return repo
}

func TestBrief_AgainstRunsChangedTestsOnOldCode(t *testing.T) {
	t.Parallel()
	repo := fixedRepo(t)
	testutil.WriteFile(t, repo, "sub/b_test.go", valueTest("TestValue"))

	out, code := runBriefCmd(t, repo, "go-test", "--against", "main", "-run", "^TestValue$", "./sub")

	for _, want := range []string{
		"(merge-base of main and HEAD)\n",
		"changed test files from your tree: sub/b_test.go\n",
		"old value",
		"re-run only the failing tests: gx brief go-test --against main ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
	assertOnlyOwnWorktree(t, repo)
}

func TestBrief_AgainstCompileFailureIsRed(t *testing.T) {
	t.Parallel()
	repo := fixedRepo(t)
	// The package is new, so the base has neither its code nor its directory.
	testutil.WriteFile(t, repo, "new/n.go", "package new\n\nfunc Added() {}\n")
	testutil.WriteFile(t, repo, "new/n_test.go",
		"package new\n\nimport \"testing\"\n\nfunc TestAdded(t *testing.T) { Added() }\n")

	out, code := runBriefCmd(t, repo, "-C", "new", "go-test", "--against=main", ".")

	if code != 1 || !strings.Contains(out, "undefined: Added") {
		t.Errorf("exit = %d, out:\n%s", code, out)
	}
	assertOnlyOwnWorktree(t, repo)
}

func TestBrief_AgainstMirrorsMovedTestsAndTestdata(t *testing.T) {
	t.Parallel()
	repo := fixedRepo(t)
	// Keeping the old file beside its new name would declare TestStable twice.
	if err := os.Remove(filepath.Join(repo, "sub/a_test.go")); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, repo, "sub/moved_test.go", stableTest)
	testutil.WriteFile(t, repo, "sub/testdata/in.txt", "x")
	testutil.WriteFile(t, repo, "sub/data_test.go", "package sub\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\n"+
		"func TestData(t *testing.T) {\n\tif _, err := os.ReadFile(\"testdata/in.txt\"); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n")

	out, code := runBriefCmd(t, repo, "go-test", "--against", "main", "./sub")

	if code != 0 || !strings.Contains(out, "PASS go-test: 2 tests") {
		t.Errorf("exit = %d, out:\n%s", code, out)
	}
	assertOnlyOwnWorktree(t, repo)
}

func TestBrief_AgainstRefusalsAndNoMatch(t *testing.T) {
	t.Parallel()
	repo := fixedRepo(t)
	for _, tc := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"no changed tests", []string{"go-test", "--against", "main", "./sub"}, 0, "no changed test files to copy"},
		{"no value", []string{"go-test", "--against"}, 2, "--against needs a ref"},
		{"bad ref", []string{"go-test", "--against", "nope", "./sub"}, 2, "brief: no merge base of nope and HEAD"},
		{"with base", []string{"go-test", "--base", "main", "--against", "main"}, 2, "use --base or --against, not both"},
		{"vitest", []string{"vitest", "--against", "main"}, 2, "--against works only with go-test"},
	} {
		out, code := runBriefCmd(t, repo, tc.args...)
		if code != tc.code || !strings.Contains(out, tc.want) {
			t.Errorf("%s: exit = %d, want %d and %q in:\n%s", tc.name, code, tc.code, tc.want, out)
		}
		assertOnlyOwnWorktree(t, repo)
	}
}

// Large: a run of zero tests on the old code could read as a red run, which needs a real checkout and go test.
func TestBrief_AgainstZeroTestsIsNoVerdict(t *testing.T) {
	t.Parallel()
	repo := fixedRepo(t)
	testutil.WriteFile(t, repo, "sub/skip_test.go",
		"package sub\n\nimport \"testing\"\n\nfunc TestSkipped(t *testing.T) { t.Skip(\"not here\") }\n")
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"no such test", []string{"-run", "^TestNone$"}, "NO VERDICT go-test: -run '^TestNone$' matched no tests"},
		{"all skipped", []string{"-run", "^TestSkipped$"}, "NO VERDICT go-test: no tests ran, 1 skipped"},
		{"repeated", []string{"--repeat", "2", "-run", "^TestNone$"}, "2 runs: 0 passed, 0 failed, 2 could not run\nbrief: -run '^TestNone$' matched no tests"},
	} {
		args := append(append([]string{"go-test", "--against", "main"}, tc.args...), "./sub")

		out, code := runBriefCmd(t, repo, args...)

		if code != 2 || !strings.Contains(out, tc.want) {
			t.Errorf("%s: exit = %d, want 2 and %q in:\n%s", tc.name, code, tc.want, out)
		}
		if strings.Contains(out, "FAIL") || strings.Contains(out, "does not exist on the base") {
			t.Errorf("%s: reads as a red run:\n%s", tc.name, out)
		}
		assertOnlyOwnWorktree(t, repo)
	}
}
