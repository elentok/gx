package brief

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/testutil"
)

// nodeStub writes an executable node_modules/.bin/<tool> under dir. It records
// its working directory and arguments to the returned file, prints the sample
// (a file name in brief/testdata, or "" for none) and exits with exit.
func nodeStub(t *testing.T, dir, tool, sample string, exit int) string {
	t.Helper()
	bin := filepath.Join(dir, "node_modules", ".bin")
	testutil.Mkdir(t, bin)
	rec := filepath.Join(t.TempDir(), tool+".args")
	script := "#!/bin/sh\npwd > '" + rec + "'\nfor a in \"$@\"; do echo \"$a\" >> '" + rec + "'; done\n"
	if sample != "" {
		abs, err := filepath.Abs(filepath.Join("..", "..", "brief", "testdata", sample))
		if err != nil {
			t.Fatal(err)
		}
		script += "cat '" + abs + "'\n"
	}
	script += "exit " + string(rune('0'+exit)) + "\n"
	testutil.WriteFile(t, bin, tool, script)
	if err := os.Chmod(filepath.Join(bin, tool), 0o755); err != nil {
		t.Fatal(err)
	}
	return rec
}

func recorded(t *testing.T, rec string) []string {
	t.Helper()
	raw, err := os.ReadFile(rec)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(raw)), "\n")
}

func TestBrief_VitestAndTscPass(t *testing.T) {
	repo := testutil.TempRepo(t)
	nodeStub(t, repo, "vitest", "vitest-pass.json", 0)
	nodeStub(t, repo, "tsc", "tsc-pass.txt", 0)
	testutil.WriteFile(t, repo, "tsconfig.json", "{}")

	out, code := runBriefCmd(t, repo, "vitest")
	first := strings.SplitN(out, "\n", 2)[0]
	if code != 0 || !strings.HasPrefix(first, "PASS vitest: 456 tests in ") {
		t.Fatalf("vitest exit %d, out:\n%s", code, out)
	}
	out, code = runBriefCmd(t, repo, "tsc", "--noEmit")
	first = strings.SplitN(out, "\n", 2)[0]
	if code != 0 || !strings.HasPrefix(first, "PASS tsc: no type errors in ") {
		t.Fatalf("tsc exit %d, out:\n%s", code, out)
	}
}

func TestBrief_VitestNoTestsRan(t *testing.T) {
	repo := testutil.TempRepo(t)
	nodeStub(t, repo, "vitest", "", 0)
	out, code := runBriefCmd(t, repo, "vitest")
	if code != 0 || !strings.HasPrefix(out, "PASS vitest: no tests ran") {
		t.Fatalf("exit %d, out:\n%s", code, out)
	}
}

func TestBrief_NodeBinaryWalkUp(t *testing.T) {
	repo := testutil.TempRepo(t)
	rec := nodeStub(t, repo, "tsc", "tsc-pass.txt", 0)
	web := filepath.Join(repo, "webui")
	testutil.Mkdir(t, filepath.Join(web, "src"))
	testutil.WriteFile(t, web, "tsconfig.json", "{}")

	// A global tsc on PATH must never be used.
	globalBin := t.TempDir()
	globalRec := nodeStub(t, globalBin, "tsc", "", 0)
	cmdtest.PrependPath(t, filepath.Join(globalBin, "node_modules", ".bin"))

	for _, args := range [][]string{{"-C", web, "tsc", "--noEmit"}, {"-C", filepath.Join(web, "src"), "tsc", "-p", "..", "--noEmit"}} {
		if out, code := runBriefCmd(t, repo, args...); code != 0 {
			t.Fatalf("%v: exit %d, out:\n%s", args, code, out)
		}
	}
	if _, err := os.Stat(globalRec); err == nil {
		t.Error("the global tsc on PATH was used")
	}
	got := recorded(t, rec)
	if evalSymlinks(t, got[0]) != filepath.Join(web, "src") {
		t.Errorf("ran in %q", got[0])
	}
}

func TestBrief_NodeForcedArgs(t *testing.T) {
	t.Parallel()
	repo := testutil.TempRepo(t)
	vrec := nodeStub(t, repo, "vitest", "vitest-pass.json", 0)
	trec := nodeStub(t, repo, "tsc", "tsc-pass.txt", 0)
	testutil.WriteFile(t, repo, "tsconfig.json", "{}")

	out, _ := runBriefCmd(t, repo, "-C", repo, "vitest", "--reporter", "verbose", "-t", "foo")
	if !strings.HasPrefix(out, "brief: --reporter replaced with json\nPASS") {
		t.Errorf("out:\n%s", out)
	}
	if got := strings.Join(recorded(t, vrec)[1:], " "); got != "run --reporter=json "+vitestCap+" -t foo" {
		t.Errorf("vitest args = %q", got)
	}

	runBriefCmd(t, repo, "vitest", "related", "src/a.ts", "src/b.ts")
	if got := strings.Join(recorded(t, vrec)[1:], " "); got != "related --run --reporter=json "+vitestCap+" src/a.ts src/b.ts" {
		t.Errorf("vitest related args = %q", got)
	}

	runBriefCmd(t, repo, "-C", repo, "tsc", "--noEmit")
	if got := strings.Join(recorded(t, trec)[1:], " "); got != "--pretty false --noEmit" {
		t.Errorf("tsc args = %q", got)
	}
}

func TestBrief_VitestWatchFalseReachesVitest(t *testing.T) {
	repo := testutil.TempRepo(t)
	rec := nodeStub(t, repo, "vitest", "vitest-pass.json", 0)
	out, code := runBriefCmd(t, repo, "vitest", "--watch=false")
	if code != 0 {
		t.Fatalf("exit %d, out:\n%s", code, out)
	}
	if got := strings.Join(recorded(t, rec)[1:], " "); got != "run --reporter=json "+vitestCap+" --watch=false" {
		t.Errorf("vitest args = %q", got)
	}
}

func TestBrief_NodeExit2Causes(t *testing.T) {
	repoWith := func(lock string) string {
		repo := testutil.TempRepo(t)
		if lock != "" {
			testutil.WriteFile(t, repo, lock, "")
		}
		return repo
	}
	oneLine := func(t *testing.T, out string, code int, want string) {
		t.Helper()
		if code != 2 || strings.Count(out, "\n") != 1 || !strings.Contains(out, want) {
			t.Errorf("exit %d, out:\n%s\nwant one line with %q", code, out, want)
		}
	}

	for _, flag := range []string{"--watch", "-w", "--watch=true"} {
		repo := repoWith("")
		nodeStub(t, repo, "vitest", "", 0)
		out, code := runBriefCmd(t, repo, "vitest", flag)
		oneLine(t, out, code, "--watch")
	}

	for _, tool := range []string{"vitest", "tsc"} {
		out, code := runBriefCmd(t, t.TempDir(), tool)
		oneLine(t, out, code, "no git root")
	}

	for lock, install := range map[string]string{
		"pnpm-lock.yaml":    "pnpm install --frozen-lockfile",
		"package-lock.json": "npm ci",
		"bun.lock":          "bun install --frozen-lockfile",
		"bun.lockb":         "bun install --frozen-lockfile",
		"yarn.lock":         "yarn install --frozen-lockfile",
		"":                  "no lockfile was found",
	} {
		repo := repoWith(lock)
		out, code := runBriefCmd(t, repo, "vitest")
		oneLine(t, out, code, install)
		if _, err := os.Stat(filepath.Join(repo, "node_modules")); err == nil {
			t.Errorf("%s: brief created node_modules", lock)
		}
	}

	repo := repoWith("")
	nodeStub(t, repo, "tsc", "", 0)
	out, code := runBriefCmd(t, repo, "tsc")
	oneLine(t, out, code, "no tsconfig")
}

func TestBrief_NodeToolMissingAtRootPrintsTheCCommand(t *testing.T) {
	t.Parallel()
	repo := testutil.TempRepo(t)
	web := filepath.Join(repo, "webui")
	nodeStub(t, web, "tsc", "", 0)
	nodeStub(t, web, "vitest", "", 0)
	nodeStub(t, filepath.Join(repo, "site"), "vitest", "", 0)
	// A package inside node_modules is never offered.
	nodeStub(t, filepath.Join(web, "node_modules", "dep"), "tsc", "", 0)

	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"tsc", "--noEmit"}, []string{"gx brief -C webui tsc --noEmit"}},
		{[]string{"vitest", "webui/src/a.test.ts", "-t", "a b"}, []string{"gx brief -C webui vitest src/a.test.ts -t 'a b'"}},
		{[]string{"vitest", filepath.Join(repo, "site", "b.test.ts")}, []string{"gx brief -C site vitest b.test.ts"}},
		{[]string{"vitest"}, []string{"gx brief -C site vitest", "gx brief -C webui vitest"}},
		{[]string{"vitest", "webui/a.test.ts", "site/b.test.ts"}, []string{"gx brief -C site vitest b.test.ts", "gx brief -C webui vitest a.test.ts"}},
	} {
		out, code := runBriefCmd(t, repo, tc.args...)
		_, commands, _ := strings.Cut(strings.TrimRight(out, "\n"), ":\n")
		if code != 2 || commands != strings.Join(tc.want, "\n") {
			t.Errorf("%v: exit %d, out:\n%s\nwant commands %q", tc.args, code, out, tc.want)
		}
	}
}

func TestBrief_NodeToolNotInstalledNamesTheInstallFolderAndTheCCommand(t *testing.T) {
	t.Parallel()
	one := testutil.TempRepo(t)
	web := filepath.Join(one, "webui")
	testutil.Mkdir(t, web)
	testutil.WriteFile(t, web, "pnpm-lock.yaml", "")
	// Lockfiles in node_modules and dot folders are never offered.
	for _, skipped := range []string{filepath.Join(web, "node_modules", "dep"), filepath.Join(one, ".cache")} {
		testutil.Mkdir(t, skipped)
		testutil.WriteFile(t, skipped, "yarn.lock", "")
	}
	two := testutil.TempRepo(t)
	for dir, lock := range map[string]string{"site": "package-lock.json", "webui": "pnpm-lock.yaml"} {
		testutil.Mkdir(t, filepath.Join(two, dir))
		testutil.WriteFile(t, filepath.Join(two, dir), lock, "")
	}

	const install = "run `pnpm install --frozen-lockfile` in webui, then `gx brief -C webui "
	for _, tc := range []struct {
		repo string
		args []string
		want string
	}{
		{one, []string{"tsc", "--noEmit"}, "; " + install + "tsc --noEmit`\n"},
		{one, []string{"vitest", "webui/src/a.test.ts"}, "; " + install + "vitest src/a.test.ts`\n"},
		{one, []string{"biome", "webui/src"}, "; " + install + "biome src`\n"},
		{two, []string{"tsc"}, "; run one of:\n" +
			"run `npm ci` in site, then `gx brief -C site tsc`\n" +
			"run `pnpm install --frozen-lockfile` in webui, then `gx brief -C webui tsc`\n"},
		{two, []string{"vitest", "webui/a.test.ts"}, "; " + install + "vitest a.test.ts`\n"},
	} {
		out, code := runBriefCmd(t, tc.repo, tc.args...)
		if code != 2 || !strings.HasSuffix(out, tc.want) {
			t.Errorf("%v: exit %d, out:\n%s\nwant suffix %q", tc.args, code, out, tc.want)
		}
	}
}

func TestBrief_BiomeMissingAtRootPrintsTheCCommand(t *testing.T) {
	t.Parallel()
	repo := testutil.TempRepo(t)
	nodeStub(t, filepath.Join(repo, "webui"), "biome", "", 0)
	out, code := runBriefCmd(t, repo, "biome", "webui/src")
	if code != 2 || !strings.HasSuffix(out, "; run:\ngx brief -C webui biome src\n") {
		t.Errorf("exit %d, out:\n%s", code, out)
	}
}

// vitestFailRepo returns a repo whose stub vitest prints the recorded report
// of 9 failing tests (7 in "seven", one nested, one with a long message).
func vitestFailRepo(t *testing.T) string {
	t.Helper()
	repo := testutil.TempRepo(t)
	nodeStub(t, repo, "vitest", "vitest-fail.json", 1)
	return repo
}

func rerunOf(out string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "re-run only the failing tests: ") {
			return l
		}
	}
	return ""
}

func TestBrief_VitestFailureLayoutAndLimits(t *testing.T) {
	out, code := runBriefCmd(t, vitestFailRepo(t), "vitest")
	if code != 1 || !strings.HasPrefix(out, "FAIL vitest: 9 failed in ") {
		t.Fatalf("exit %d, out:\n%s", code, out)
	}

	// Seam 1: location, then name, then message; stack frames are dropped.
	want := "/repo/webui/src/tmpbrief7.test.ts\n  long message\n    Error: line 0\n"
	if !strings.Contains(out, want) || !strings.Contains(out, "  seven fails 1\n    AssertionError: expected 1 to be +0 // Object.is equality\n") {
		t.Errorf("layout differs from the Go report:\n%s", out)
	}
	if strings.Contains(out, "    at ") {
		t.Errorf("stack frames shown:\n%s", out)
	}
	if !strings.Contains(out, "  outer inner nested fails\n") {
		t.Errorf("nested describe name missing:\n%s", out)
	}
	if !strings.Contains(out, "line 9") || strings.Contains(out, "line 10") || !strings.Contains(out, "more lines cut") {
		t.Errorf("long message not limited to 10 lines:\n%s", out)
	}

	// Seam 2: 5 in full, the rest by name.
	if !strings.Contains(out, "  seven fails 4\n    AssertionError") || strings.Contains(out, "  seven fails 5\n    AssertionError") {
		t.Errorf("not exactly 5 units in full:\n%s", out)
	}
	if !strings.Contains(out, "  seven fails 7\n") || !strings.Contains(out, "4 more failures are listed by name only") {
		t.Errorf("by-name units missing:\n%s", out)
	}
}

func TestBrief_VitestRerunKeepsArgsAndC(t *testing.T) {
	repo := vitestFailRepo(t)
	out, code := runBriefCmd(t, t.TempDir(), "-C", repo, "vitest", "-t", "seven", "src/a.test.ts")
	if code != 1 {
		t.Fatalf("exit %d, out:\n%s", code, out)
	}
	rerun := rerunOf(out)
	for _, want := range []string{"gx brief -C " + repo + " vitest -t seven /repo/webui/src/tmpbrief7.test.ts"} {
		if !strings.Contains(rerun, want) {
			t.Errorf("re-run line lacks %q: %q", want, rerun)
		}
	}
	if strings.Contains(rerun, "^(") || strings.Contains(rerun, "seven fails") {
		t.Errorf("generated name filter in the file form: %q", rerun)
	}
}

func TestBrief_VitestImportErrorIsLabelledFileFailed(t *testing.T) {
	repo := testutil.TempRepo(t)
	nodeStub(t, repo, "vitest", "vitest-import-error.json", 1)
	out, code := runBriefCmd(t, repo, "vitest")
	if code != 1 || !strings.Contains(out, "  file failed\n") || !strings.Contains(out, "Failed to resolve import") ||
		strings.Contains(out, "build failed") || rerunOf(out) != "" {
		t.Errorf("exit %d, out:\n%s", code, out)
	}
}

func TestBrief_VitestCrashedReporterFallsBackToRawHead(t *testing.T) {
	repo := testutil.TempRepo(t)
	nodeStub(t, repo, "vitest", "vitest-truncated.json", 1)
	out, code := runBriefCmd(t, repo, "vitest")
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if code != 1 || !strings.HasPrefix(out, "FAIL vitest: exit 1 in ") || len(lines) != 1+1+1 || rerunOf(out) != "" {
		t.Errorf("exit %d, out:\n%s", code, out)
	}
}

func TestBrief_VitestLogHasFullOutputAndIsLast(t *testing.T) {
	out, _ := runBriefCmd(t, vitestFailRepo(t), "vitest")
	logPath := lastLine(out)
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(logPath, "-vitest.log") || !strings.Contains(string(raw), "line 29") || !strings.Contains(string(raw), strings.Repeat("x", 1000)) {
		t.Errorf("log %s lacks the cut text", logPath)
	}
}

// tscFailRepo returns a repo whose stub tsc prints the recorded diagnostics of
// 7 files, one error each except the last, which has two (one multi-line).
func tscFailRepo(t *testing.T, sample string) string {
	t.Helper()
	repo := testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "tsconfig.json", "{}")
	nodeStub(t, repo, "tsc", sample, 2)
	return repo
}

func TestBrief_TscFailureGroupsByFileWithLimits(t *testing.T) {
	out, code := runBriefCmd(t, tscFailRepo(t, "tsc-fail.txt"), "tsc", "--noEmit")
	if code != 1 || !strings.HasPrefix(out, "FAIL tsc: 7 failed in ") {
		t.Fatalf("exit %d, out:\n%s", code, out)
	}

	// Seam 1: per file, an error count, then its diagnostics; 5 in full.
	if !strings.Contains(out, "src/tmpbrief1.ts\n  1 error\n    (1,14): error TS2322: Type 'string' is not assignable to type 'number'.\n") {
		t.Errorf("file layout differs:\n%s", out)
	}
	if !strings.Contains(out, "src/tmpbrief5.ts\n  1 error\n    (1,14)") || strings.Contains(out, "src/tmpbrief6.ts\n  1 error\n    (1,14)") {
		t.Errorf("not exactly 5 files in full:\n%s", out)
	}
	if !strings.Contains(out, "src/tmpbrief7.ts\n  2 errors\n") || !strings.Contains(out, "2 more failures are listed by name only") {
		t.Errorf("by-name files missing:\n%s", out)
	}

	// Seam 3: no re-run line; the log path is last.
	if rerunOf(out) != "" || !strings.HasSuffix(lastLine(out), "-tsc.log") {
		t.Errorf("re-run line or log path wrong:\n%s", out)
	}
}

func TestBrief_BiomeFailsOnAnInfoThoughBiomeExitsZero(t *testing.T) {
	repo := testutil.TempRepo(t)
	rec := nodeStub(t, repo, "biome", "biome-info.txt", 0)
	out, code := runBriefCmd(t, repo, "biome")
	if code != 1 || !strings.HasPrefix(out, "FAIL biome: 1 failed in ") {
		t.Fatalf("exit %d, out:\n%s", code, out)
	}
	if !strings.Contains(out, "src/a.ts") || !strings.Contains(out, "lint/style/useTemplate") || !strings.HasSuffix(lastLine(out), "-biome.log") {
		t.Errorf("file, rule or log path missing:\n%s", out)
	}
	got := strings.Join(recorded(t, rec)[1:], " ")
	if got != "lint --reporter=json --diagnostic-level=info --max-diagnostics=none" {
		t.Errorf("biome args = %q", got)
	}
}

func TestBrief_BiomeCleanPasses(t *testing.T) {
	repo := testutil.TempRepo(t)
	nodeStub(t, repo, "biome", "biome-clean.txt", 0)
	out, code := runBriefCmd(t, repo, "biome")
	if code != 0 || !strings.HasPrefix(out, "PASS biome: no findings in ") {
		t.Fatalf("exit %d, out:\n%s", code, out)
	}
}

func TestBrief_TscLongDiagnosticIsCut(t *testing.T) {
	out, code := runBriefCmd(t, tscFailRepo(t, "tsc-long.txt"), "tsc")
	if code != 1 || !strings.Contains(out, "src/tmpbrief1.ts\n  2 errors\n") {
		t.Fatalf("exit %d, out:\n%s", code, out)
	}
	// Seam 2: 10 lines, then a notice; long lines are cut.
	if !strings.Contains(out, "The types of 'i.j'") || strings.Contains(out, "The types of 'j.k'") || !strings.Contains(out, "more lines cut") {
		t.Errorf("text not limited to 10 lines:\n%s", out)
	}
	if strings.Contains(out, strings.Repeat("x", 301)) {
		t.Errorf("long line not cut:\n%s", out)
	}
}

func TestBrief_NodeUnparsedFailureFallsBackToRawHead(t *testing.T) {
	repo := testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "tsconfig.json", "{}")
	for _, tool := range []string{"vitest", "tsc"} {
		nodeStub(t, repo, tool, "", 1)
	}
	for _, tool := range []string{"vitest", "tsc"} {
		out, code := runBriefCmd(t, repo, tool)
		if code != 1 || !strings.HasPrefix(out, "FAIL "+tool+": exit 1 in ") || !strings.Contains(lastLine(out), "-"+tool+".log") {
			t.Errorf("%s: exit %d, out:\n%s", tool, code, out)
		}
	}
}

// vitestCap is the worker cap brief adds when the caller sets none.
var vitestCap = "--maxWorkers=" + strconv.Itoa(brief.VitestMaxWorkers(runtime.NumCPU()))

func TestBrief_VitestKeepsCallerMaxWorkers(t *testing.T) {
	repo := testutil.TempRepo(t)
	rec := nodeStub(t, repo, "vitest", "vitest-pass.json", 0)
	runBriefCmd(t, repo, "vitest", "--maxWorkers=1")
	if got := strings.Join(recorded(t, rec)[1:], " "); got != "run --reporter=json --maxWorkers=1" {
		t.Errorf("vitest args = %q", got)
	}
}
