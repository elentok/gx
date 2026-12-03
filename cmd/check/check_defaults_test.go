package check

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/testutil"
)

// fakeTools puts shell scripts for names first on a PATH that holds nothing
// else but sh and git, so a tool not named here is not installed. Each script
// appends "<name> <args>" to the returned log. body maps a name to extra shell
// run after logging ($@ are the args).
func fakeTools(t *testing.T, body map[string]string, names ...string) (logPath string) {
	t.Helper()
	bin := t.TempDir()
	logPath = filepath.Join(t.TempDir(), "tools.log")
	for _, name := range names {
		script := "#!/bin/sh\necho \"" + name + " $*\" >> '" + logPath + "'\n" + body[name] + "\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, real := range []string{"sh", "git"} {
		p, err := exec.LookPath(real)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(p, filepath.Join(bin, real)); err != nil {
			t.Fatal(err)
		}
	}
	cmdtest.SetEnvFor(t, "PATH", bin)
	return logPath
}

func readLog(t *testing.T, p string) string {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(data)
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return string(out)
}

func TestCheck_BasedpyrightFailsOnErrorsOnly(t *testing.T) {
	t.Parallel()
	repo := checkRepo(t, `{}`)
	tools := fakeTools(t, nil, "basedpyright", "ty")
	testutil.WriteFile(t, repo, "a.py", "x = 1\n")

	out, code := runCheckCmd(t, repo)
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if got := readLog(t, tools); !strings.Contains(got, "basedpyright --level error a.py") {
		t.Errorf("basedpyright must ignore warnings (they exit 1):\n%s", got)
	}
}

func TestCheck_DefaultsRunOnlyRowsOfChangedFiles(t *testing.T) {
	t.Parallel()
	repo := checkRepo(t, `{}`)
	tools := fakeTools(t, nil, "gofmt", "shfmt", "shellcheck", "basedpyright", "ty", "go")
	testutil.WriteFile(t, repo, "a.go", "package a\n")
	testutil.WriteFile(t, repo, "run.sh", "echo hi\n")

	out, code := runCheckCmd(t, repo)
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	got := readLog(t, tools)
	for _, want := range []string{"gofmt -w a.go", "shfmt -w run.sh", "shellcheck run.sh", "go vet .\n", "go build -o " + os.DevNull + " .\n", "go test -json -timeout=30m ."} {
		if !strings.Contains(got, want) {
			t.Errorf("tool log lacks %q:\n%s", want, got)
		}
	}
	for _, not := range []string{"basedpyright", "ty "} {
		if strings.Contains(got, not) {
			t.Errorf("tool log has %q:\n%s", not, got)
		}
	}
	if !strings.Contains(out, "skip  guards     not configured") {
		t.Errorf("guards line:\n%s", out)
	}
}

func TestCheck_SkipWithoutDefaultNamesTheChangedExtensions(t *testing.T) {
	repo := checkRepo(t, `{}`)
	fakeTools(t, nil)
	testutil.WriteFile(t, repo, "a.md", "# a\n")
	testutil.WriteFile(t, repo, "b.md", "# b\n")
	testutil.WriteFile(t, repo, "Justfile", "x:\n")
	testutil.WriteFile(t, repo, "web/package.json", `{}`)

	out, code := runCheckCmd(t, repo)
	if code != 3 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	want := "no default for .json, .md, Justfile files, set a command in .gx/checks.json"
	for _, line := range []string{"skip  format     ", "skip  lint       ", "skip  typecheck  ", "skip  test       "} {
		if !strings.Contains(out, line+want) {
			t.Errorf("output lacks %q:\n%s", line+want, out)
		}
	}
	if !strings.Contains(out, "skip  guards     not configured") {
		t.Errorf("guards line:\n%s", out)
	}
}

func TestCheck_SkipWithoutDefaultNamesTheMainFile(t *testing.T) {
	repo := testutil.TempRepo(t)
	testutil.WriteFile(t, repo, ".gx/config.json", `{"checks":{}}`)
	testutil.CommitAll(t, repo, "checks")
	fakeTools(t, nil)
	testutil.WriteFile(t, repo, "a.md", "# a\n")

	out, code := runCheckCmd(t, repo)
	want := "no default for .md files, set a command in the checks key of .gx/config.json"
	if code != 3 || !strings.Contains(out, want) {
		t.Errorf("exit %d, want %q\n%s", code, want, out)
	}
}

// The real go tool: a fake cannot show which directories it refuses or what it writes.
func TestCheck_GoDefaultsSkipUnbuildableDirsAndWriteNoBinary(t *testing.T) {
	t.Parallel()
	repo := checkRepo(t, `{}`)
	testutil.WriteFile(t, repo, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, repo, "guard/a_test.go", "package guard\n")
	testutil.WriteFile(t, repo, "never/a.go", "//go:build never\n\npackage never\n")

	out, _ := runCheckCmd(t, repo, "--kind", "typecheck")
	if !strings.Contains(out, "skip  typecheck  no Go package to build") {
		t.Errorf("nothing to build:\n%s", out)
	}

	// A single main package is the case where go build writes a binary.
	testutil.WriteFile(t, repo, "cmd/tool/main.go", "package main\n\nfunc main() {}\n")
	before := gitOut(t, repo, "status", "--porcelain", "-uall", "--ignored")
	out, code := runCheckCmd(t, repo, "--kind", "lint,typecheck")
	if code != 0 || !strings.Contains(out, "pass  lint") || !strings.Contains(out, "pass  typecheck") {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if after := gitOut(t, repo, "status", "--porcelain", "-uall", "--ignored"); after != before {
		t.Errorf("files changed:\nbefore:\n%safter:\n%s", before, after)
	}
}

func TestCheck_DefaultsMatchExtensionlessShebangFiles(t *testing.T) {
	repo := checkRepo(t, `{}`)
	tools := fakeTools(t, nil, "shellcheck", "shfmt")
	testutil.WriteFile(t, repo, "bin-bash", "#!/usr/bin/env bash\necho\n")
	testutil.WriteFile(t, repo, "bin-perl", "#!/usr/bin/perl\n")
	testutil.WriteFile(t, repo, "notes", "just text\n")

	runCheckCmd(t, repo)
	got := readLog(t, tools)
	if !strings.Contains(got, "shellcheck bin-bash\n") || strings.Contains(got, "perl") || strings.Contains(got, "notes") {
		t.Errorf("tool log:\n%s", got)
	}
}

func TestCheck_ConfigWithOnlyTestRunsDefaultsForTheOtherKinds(t *testing.T) {
	repo := checkRepo(t, `{"test":"echo configured-test"}`)
	tools := fakeTools(t, nil, "gofmt", "echo")
	testutil.WriteFile(t, repo, "a.go", "package a\n")

	out, code := runCheckCmd(t, repo)
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if got := readLog(t, tools); !strings.Contains(got, "gofmt -w a.go") {
		t.Errorf("format default did not run:\n%s", got)
	}
	if logOf(t, out, "test") == "" {
		t.Errorf("configured test did not run:\n%s", out)
	}
}

func TestCheck_FullPairWithoutChangedRunsDefaultOnChangedRun(t *testing.T) {
	repo := checkRepo(t, `{"format":{"full":"echo full-format"}}`)
	tools := fakeTools(t, nil, "gofmt")
	testutil.WriteFile(t, repo, "a.go", "package a\n")

	runCheckCmd(t, repo, "--kind", "format")
	if got := readLog(t, tools); !strings.Contains(got, "gofmt -w a.go") {
		t.Errorf("default did not run:\n%s", got)
	}
}

func TestCheck_MissingDefaultToolSkipsButConfiguredMissingToolFails(t *testing.T) {
	repo := checkRepo(t, `{"lint":"no-such-tool-xyz"}`)
	fakeTools(t, nil)
	testutil.WriteFile(t, repo, "run.sh", "echo hi\n")

	out, code := runCheckCmd(t, repo)
	if code != 1 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	for _, want := range []string{"skip  format     shfmt not installed", "fail  lint"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestCheck_NothingRunsWhenEveryDefaultToolIsMissing(t *testing.T) {
	repo := checkRepo(t, `{}`)
	fakeTools(t, nil)
	testutil.WriteFile(t, repo, "run.sh", "echo hi\n")

	if out, code := runCheckCmd(t, repo); code != 3 || !strings.Contains(out, "shellcheck not installed") {
		t.Fatalf("exit %d\n%s", code, out)
	}
}

func TestCheck_ServerFileRunsBriefGoTestNotMakeTarget(t *testing.T) {
	repo := checkRepo(t, `{}`)
	tools := fakeTools(t, nil, "go", "make")
	testutil.WriteFile(t, repo, "Makefile", "test-server:\n\techo sharded\n")
	testutil.WriteFile(t, repo, "server/s.go", "package server\n")
	testutil.CommitAll(t, repo, "server")
	testutil.WriteFile(t, repo, "server/s.go", "package server // changed\n")

	out, code := runCheckCmd(t, repo, "--kind", "test")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	got := readLog(t, tools)
	if !strings.Contains(got, "go test -json -timeout=30m -parallel=") || !strings.Contains(got, " ./server") || strings.Contains(got, "make") {
		t.Errorf("tool log:\n%s", got)
	}
}

func TestCheck_StagedRestagesFilesFormatRewrote(t *testing.T) {
	repo := checkRepo(t, `{}`)
	fakeTools(t, map[string]string{"gofmt": `echo "// formatted" >> "$2"`}, "gofmt")
	testutil.WriteFile(t, repo, "a.go", "package a\n")
	testutil.MustGitExported(t, repo, "add", "a.go")

	out, code := runCheckCmd(t, repo, "--staged", "--kind", "format")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	staged := gitOut(t, repo, "diff", "--cached", "--", "a.go")
	if !strings.Contains(staged, "// formatted") {
		t.Errorf("rewritten content is not staged:\n%s", staged)
	}
	if left := gitOut(t, repo, "diff", "--", "a.go"); strings.TrimSpace(left) != "" {
		t.Errorf("working tree differs from the index:\n%s", left)
	}
	if !strings.Contains(out, "re-staged 1 file: a.go that format rewrote") {
		t.Errorf("output lacks the re-stage note:\n%s", out)
	}
}

func TestCheck_ChangedRunReportsFormatRewriteWithoutStaging(t *testing.T) {
	repo := checkRepo(t, `{}`)
	fakeTools(t, map[string]string{"gofmt": `echo "// formatted" >> "$2"`}, "gofmt")
	testutil.WriteFile(t, repo, "a.go", "package a\n")

	out, _ := runCheckCmd(t, repo, "--kind", "format")
	if !strings.Contains(out, "format changed 1 file: a.go in the working tree") {
		t.Errorf("output:\n%s", out)
	}
	if staged := gitOut(t, repo, "diff", "--cached", "--name-only"); strings.TrimSpace(staged) != "" {
		t.Errorf("staged: %q", staged)
	}
}

func TestCheck_FormatRewriteNoteListsTenPathsThenCountsTheRest(t *testing.T) {
	repo := checkRepo(t, `{}`)
	fakeTools(t, map[string]string{"gofmt": `shift; for f in "$@"; do echo "// formatted" >> "$f"; done`}, "gofmt")
	var want []string
	for i := 0; i < 12; i++ {
		name := fmt.Sprintf("f%02d.go", i)
		testutil.WriteFile(t, repo, name, "package a\n")
		if i < 10 {
			want = append(want, name)
		}
	}

	out, _ := runCheckCmd(t, repo, "--kind", "format")
	note := "format changed 12 files: " + strings.Join(want, ", ") + " and 2 more in the working tree"
	if !strings.Contains(out, note) {
		t.Errorf("want %q in:\n%s", note, out)
	}
}

func TestCheck_FullRunTestsEveryGoDirectory(t *testing.T) {
	repo := checkRepo(t, `{}`)
	tools := fakeTools(t, nil, "go")
	testutil.WriteFile(t, repo, "a.go", "package a\n")
	testutil.WriteFile(t, repo, "pkg/b.go", "package pkg\n")
	testutil.WriteFile(t, repo, "pkg/testdata/c.go", "package c\n")
	testutil.CommitAll(t, repo, "go files")

	out, code := runCheckCmd(t, repo, "--full", "--kind", "test")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if got := readLog(t, tools); !strings.Contains(got, "go test -json -timeout=30m . ./pkg\n") {
		t.Errorf("tool log:\n%s", got)
	}
}

func TestCheck_FailingGoTestIsNamedUnderTheTestLine(t *testing.T) {
	t.Parallel()
	repo := testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, repo, "a_test.go", "package tiny\n\nimport \"testing\"\n\nfunc TestBroken(t *testing.T) { t.Fatal(\"boom\") }\nfunc TestFine(t *testing.T) {}\n")

	out, code := runCheckCmd(t, repo, "--kind", "test")
	if code != 1 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if !strings.Contains(out, "fail  test") || !strings.Contains(out, "\n  example.com/tiny.TestBroken\n") {
		t.Errorf("output lacks the failing test name:\n%s", out)
	}
	if strings.Contains(out, "TestFine") {
		t.Errorf("passing test is named:\n%s", out)
	}
	if !strings.Contains(out, "test log: ") {
		t.Errorf("output lacks the log path:\n%s", out)
	}
}

func TestCheck_BriefCannotRunIsAFail(t *testing.T) {
	repo := checkRepo(t, `{}`)
	// A package with a tsconfig but no node_modules anywhere: tsc cannot be found.
	testutil.WriteFile(t, repo, "web/package.json", `{}`)
	testutil.WriteFile(t, repo, "web/tsconfig.json", `{}`)
	testutil.WriteFile(t, repo, "web/pnpm-lock.yaml", "")
	testutil.WriteFile(t, repo, "web/node_modules/.keep", "")
	testutil.WriteFile(t, repo, "web/a.ts", "export {}\n")

	out, code := runCheckCmd(t, repo, "--kind", "typecheck")
	if code != 1 || !strings.Contains(out, "fail  typecheck") {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if !strings.Contains(out, "tsc not found") {
		t.Errorf("brief's reason is missing:\n%s", out)
	}
}

func TestCheck_JSPackageWithoutNodeModulesInstallsFirst(t *testing.T) {
	repo := checkRepo(t, `{}`)
	tools := fakeTools(t, nil, "pnpm")
	testutil.WriteFile(t, repo, "web/package.json", `{"devDependencies":{"prettier":"3"}}`)
	testutil.WriteFile(t, repo, "web/pnpm-lock.yaml", "")
	testutil.WriteFile(t, repo, "web/a.ts", "export {}\n")

	out, code := runCheckCmd(t, repo, "--kind", "format")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if got := readLog(t, tools); got != "pnpm install --frozen-lockfile\npnpm exec prettier --write a.ts\n" {
		t.Errorf("tool log:\n%s", got)
	}
}

func TestCheck_FormatPrefersBiomeOverPrettier(t *testing.T) {
	repo := checkRepo(t, `{}`)
	tools := fakeTools(t, nil, "pnpm")
	testutil.WriteFile(t, repo, "web/package.json", `{"devDependencies":{"@biomejs/biome":"2","prettier":"3"}}`)
	testutil.WriteFile(t, repo, "web/pnpm-lock.yaml", "")
	testutil.WriteFile(t, repo, "web/node_modules/.keep", "")
	testutil.WriteFile(t, repo, "web/a.ts", "export {}\n")

	out, code := runCheckCmd(t, repo, "--kind", "format")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if got := readLog(t, tools); got != "pnpm exec biome format --write --no-errors-on-unmatched a.ts\n" {
		t.Errorf("tool log:\n%s", got)
	}
}

func TestCheck_FailingBiomeFormatNamesTheUnformattedFiles(t *testing.T) {
	report := `{"summary":{"errors":1},"diagnostics":[{"severity":"error","message":"Formatter would have printed the following content:","category":"format","location":{"path":"src/a.ts"}}]}`
	for name, tc := range map[string]struct {
		report string
		named  bool
	}{
		"readable report": {report: report, named: true},
		"no report":       {report: "biome crashed"},
	} {
		t.Run(name, func(t *testing.T) {
			repo := checkRepo(t, `{}`)
			fake := `case "$*" in *--reporter=json*) echo '` + tc.report + `';; *) echo "the biome diff";; esac; exit 1`
			tools := fakeTools(t, map[string]string{"pnpm": fake}, "pnpm")
			testutil.WriteFile(t, repo, "web/package.json", `{"devDependencies":{"@biomejs/biome":"2"}}`)
			testutil.WriteFile(t, repo, "web/pnpm-lock.yaml", "")
			testutil.WriteFile(t, repo, "web/node_modules/.keep", "")
			testutil.WriteFile(t, repo, "web/src/a.ts", "export {}\n")

			out, code := runCheckCmd(t, repo, "--kind", "format")
			if code != 1 || !strings.Contains(out, "fail  format") {
				t.Fatalf("exit %d\n%s", code, out)
			}
			if got := strings.Contains(out, "needs formatting: web/src/a.ts"); got != tc.named {
				t.Errorf("file named = %v, want %v:\n%s", got, tc.named, out)
			}
			// With no file to name, the summary falls back to the log tail.
			if tc.named && strings.Contains(out, "the biome diff") {
				t.Errorf("summary holds the diff:\n%s", out)
			}
			log := logOf(t, out, "format")
			if !strings.Contains(log, "the biome diff") || strings.Contains(log, `{"summary"`) {
				t.Errorf("log must hold the readable output only:\n%s", log)
			}
			// The second run only reads: it must not carry --write.
			want := "pnpm exec biome format --no-errors-on-unmatched --reporter=json --max-diagnostics=none src/a.ts\n"
			if got := readLog(t, tools); !strings.HasSuffix(got, want) {
				t.Errorf("tool log lacks the report run:\n%s", got)
			}
		})
	}
}

func TestCheck_FormatLogNamesTenFilesThenCountsTheRest(t *testing.T) {
	repo := checkRepo(t, `{}`)
	tools := fakeTools(t, nil, "gofmt")
	var names []string
	for i := range 12 {
		name := fmt.Sprintf("f%02d.go", i)
		testutil.WriteFile(t, repo, name, "package a\n")
		names = append(names, name)
	}

	out, code := runCheckCmd(t, repo, "--kind", "format")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	want := "$ gofmt -w 12 files: " + strings.Join(names[:10], ", ") + " and 2 more\n"
	if log := logOf(t, out, "format"); !strings.Contains(log, want) || strings.Contains(log, "f11.go") {
		t.Errorf("want %q in the log:\n%s", want, log)
	}
	if got := readLog(t, tools); got != "gofmt -w "+strings.Join(names, " ")+"\n" {
		t.Errorf("the command that runs must keep every file:\n%s", got)
	}
}

func TestCheck_FailedFrozenInstallFailsTheKindWithItsOutputInTheLog(t *testing.T) {
	repo := checkRepo(t, `{}`)
	fakeTools(t, map[string]string{"pnpm": `echo "lockfile is out of date"; exit 1`}, "pnpm")
	testutil.WriteFile(t, repo, "web/package.json", `{"devDependencies":{"prettier":"3"}}`)
	testutil.WriteFile(t, repo, "web/pnpm-lock.yaml", "")
	testutil.WriteFile(t, repo, "web/a.ts", "export {}\n")

	out, code := runCheckCmd(t, repo, "--kind", "format")
	if code != 1 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if got := logOf(t, out, "format"); !strings.Contains(got, "lockfile is out of date") {
		t.Errorf("log lacks the install output:\n%s", got)
	}
}

func TestCheck_JSPackageWithoutLockfileIsSkipped(t *testing.T) {
	repo := checkRepo(t, `{}`)
	tools := fakeTools(t, nil, "npm", "npx")
	testutil.WriteFile(t, repo, "web/package.json", `{"devDependencies":{"prettier":"3"}}`)
	testutil.WriteFile(t, repo, "web/a.ts", "export {}\n")

	out, code := runCheckCmd(t, repo, "--kind", "format")
	if code != 3 || !strings.Contains(out, "skip  format     web: no lockfile") {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if got := readLog(t, tools); got != "" {
		t.Errorf("a tool ran:\n%s", got)
	}
}

func TestCheck_JSPackageWithoutFormatterSaysNoFormatterInsteadOfNoMatchingFiles(t *testing.T) {
	repo := checkRepo(t, `{}`)
	tools := fakeTools(t, nil, "npm", "npx")
	testutil.WriteFile(t, repo, "web/package.json", `{"devDependencies":{"eslint":"9"}}`)
	testutil.WriteFile(t, repo, "web/package-lock.json", "")
	testutil.WriteFile(t, repo, "web/node_modules/.keep", "")
	testutil.WriteFile(t, repo, "web/a.ts", "export {}\n")

	out, code := runCheckCmd(t, repo, "--kind", "format")
	if code != 3 || !strings.Contains(out, "web: no biome or prettier") || strings.Contains(out, "no matching files") {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if got := readLog(t, tools); got != "" {
		t.Errorf("a tool ran:\n%s", got)
	}
}

func TestCheck_JSPackageWithoutToolSkipNamesTheTool(t *testing.T) {
	for kind, tool := range map[string]string{"lint": "eslint", "test": "vitest"} {
		t.Run(kind, func(t *testing.T) {
			repo := checkRepo(t, `{}`)
			tools := fakeTools(t, nil, "npm", "npx")
			testutil.WriteFile(t, repo, "web/package.json", `{}`)
			testutil.WriteFile(t, repo, "web/package-lock.json", "")
			testutil.WriteFile(t, repo, "web/node_modules/.keep", "")
			testutil.WriteFile(t, repo, "web/a.ts", "export {}\n")

			out, code := runCheckCmd(t, repo, "--kind", kind)
			if code != 3 || !strings.Contains(out, "web: no "+tool) || strings.Contains(out, "no matching files") {
				t.Fatalf("exit %d\n%s", code, out)
			}
			if got := readLog(t, tools); got != "" {
				t.Errorf("a tool ran:\n%s", got)
			}
		})
	}
}

func TestCheck_JSToolListedOnlyInWorkspaceRootRuns(t *testing.T) {
	repo := checkRepo(t, `{}`)
	tools := fakeTools(t, nil, "pnpm")
	testutil.WriteFile(t, repo, "package.json", `{"devDependencies":{"eslint":"9"}}`)
	testutil.WriteFile(t, repo, "pnpm-lock.yaml", "")
	testutil.WriteFile(t, repo, "node_modules/.keep", "")
	testutil.WriteFile(t, repo, "packages/web/package.json", `{}`)
	testutil.WriteFile(t, repo, "packages/web/a.ts", "export {}\n")

	out, code := runCheckCmd(t, repo, "--kind", "lint")
	if code != 0 {
		t.Fatalf("exit %d\n%s", code, out)
	}
	if got := readLog(t, tools); got != "pnpm exec eslint a.ts\n" {
		t.Errorf("tool log (no install, member package runs from its dir):\n%s", got)
	}
}
