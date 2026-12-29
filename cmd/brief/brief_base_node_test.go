package brief

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/testutil"
)

// fakePnpm "installs" a vitest and a playwright that fail one test, and records
// each of its runs as "<dir> <args>" in the file it returns. With a `broken`
// file next to the lockfile the install fails.
func fakePnpm(t *testing.T) (record string) {
	t.Helper()
	bin := t.TempDir()
	record = filepath.Join(bin, "record")
	script := fmt.Sprintf(`#!/bin/sh
echo "$PWD $*" >>%q
if [ -e broken ]; then echo ERR_PNPM_OUTDATED_LOCKFILE; exit 1; fi
mkdir -p node_modules/.bin
cat >node_modules/.bin/vitest <<'EOF'
#!/bin/sh
printf '{"numTotalTestSuites":1,"numTotalTests":1,"testResults":[{"name":"%%s/a.test.ts","status":"failed","assertionResults":[{"fullName":"adds two numbers","status":"failed","failureMessages":["boom"]}]}]}\n' "$(pwd -P)"
exit 1
EOF
cat >node_modules/.bin/playwright <<'EOF'
#!/bin/sh
cat dist/index.html
if [ -n "$FAKE_FAILED_FLOW" ]; then
printf '  1) [chromium] › e2e/a.e2e.ts:3:1 › %%s ───\n\n    boom\n\n  1 failed\n' "$FAKE_FAILED_FLOW"
exit 1
fi
echo "  1 passed"
EOF
chmod +x node_modules/.bin/vitest node_modules/.bin/playwright
`, record)
	if err := os.WriteFile(filepath.Join(bin, "pnpm"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	cmdtest.SetEnvFor(t, "PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return record
}

// nodeBaseRepo returns a repo whose webui/ has a test of each kind committed on
// main, and a newer one of each on the branch.
func nodeBaseRepo(t *testing.T) string {
	t.Helper()
	repo := testutil.TempRepo(t)
	for path, content := range map[string]string{
		"webui/pnpm-lock.yaml":           "",
		"webui/a.test.ts":                "",
		"webui/e2e/playwright.config.ts": "",
		"webui/e2e/a.e2e.ts":             "",
		"Makefile":                       "web-build:\n\tmkdir -p webui/dist\n\techo built-from-base >webui/dist/index.html\n",
	} {
		testutil.WriteFile(t, repo, path, content)
	}
	testutil.CommitAll(t, repo, "base")
	testutil.MustGitExported(t, repo, "checkout", "-b", "feature")
	testutil.WriteFile(t, repo, "webui/new.test.ts", "")
	testutil.WriteFile(t, repo, "webui/e2e/new.e2e.ts", "")
	testutil.WriteFile(t, repo, "Makefile", "web-build:\n\tfalse\n")
	testutil.CommitAll(t, repo, "branch")
	return repo
}

// Large: node tools could run without an install or test the branch's UI, which needs a real checkout and processes.
func TestBrief_BaseNodeToolsInstallAndRunInTheCheckout(t *testing.T) {
	t.Parallel()
	record := fakePnpm(t)
	repo := nodeBaseRepo(t)
	project := cmdtest.AddProject(t, cmdtest.IsolateTicketStore(t), "mine", repo)
	testutil.EnsureEpicTicketMD(t, filepath.Join(project, "follow-ups"))
	testutil.WriteFile(t, project, "follow-ups/issues/07-x.md",
		"---\nid: \"07\"\nstatus: draft\ntype: research\n---\n\n# 07 — Flaky one\n\n## Problem\n\n`adds two numbers` in a.e2e.ts flakes.\n")
	const hit = "known follow-up: mine:follow-ups/07  Flaky one\n"

	// A failing vitest run: the follow-up is found by the failed test's name.
	out, code := runBriefCmd(t, repo, "-C", "webui", "vitest", "--base", "main", "related", "src.ts")
	if code != 1 || !strings.HasPrefix(out, hit) || !strings.Contains(out, "FAIL vitest: 1 failed") {
		t.Fatalf("vitest: exit = %d, out:\n%s", code, out)
	}
	if want := "re-run only the failing tests: gx brief -C webui vitest --base main a.test.ts -t "; !strings.Contains(out, want) {
		t.Errorf("no %q in:\n%s", want, out)
	}

	out, code = runBriefCmd(t, repo, "-C", "webui", "vitest", "--base", "main", "--repeat", "2", "a.test.ts")
	if code != 1 || !strings.Contains(out, "2 runs: 0 passed, 2 failed") {
		t.Errorf("repeat: exit = %d, out:\n%s", code, out)
	}

	// Playwright from the root, found by the file name; the UI is the base's.
	out, code = runBriefCmd(t, repo, "playwright", "--base", "main", "a.e2e.ts")
	if code != 0 || !strings.HasPrefix(out, hit) || !strings.Contains(out, "PASS playwright: 1 test") {
		t.Fatalf("playwright: exit = %d, out:\n%s", code, out)
	}
	log, err := os.ReadFile(lastLine(out))
	if err != nil || !strings.Contains(string(log), "built-from-base") {
		t.Errorf("the UI was not built from the base (%v):\n%s", err, log)
	}

	installs, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(installs)), "\n")
	if len(lines) != 3 {
		t.Fatalf("want one install per brief run, got:\n%s", installs)
	}
	for _, l := range lines {
		dir, args, _ := strings.Cut(l, " ")
		if !strings.HasSuffix(dir, "/tree/webui") || args != "install --frozen-lockfile" {
			t.Errorf("install = %q, want a frozen install in the base webui", l)
		}
	}
	assertOnlyOwnWorktree(t, repo)
}

// Large: a run that names a file could drop the tickets of the flows that failed; needs a real checkout and run.
func TestBrief_BaseSearchesFailedFlowsWhenArgsNameAFile(t *testing.T) {
	t.Parallel()
	fakePnpm(t)
	cmdtest.SetEnvFor(t, "FAKE_FAILED_FLOW", "88. Phone, Agents page")
	repo := nodeBaseRepo(t)
	project := cmdtest.AddProject(t, cmdtest.IsolateTicketStore(t), "mine", repo)
	testutil.EnsureEpicTicketMD(t, filepath.Join(project, "follow-ups"))
	for id, text := range map[string]string{"07": "a.e2e.ts is slow.", "08": "flows 189, 245 and 88 flake."} {
		testutil.WriteFile(t, project, "follow-ups/issues/"+id+"-x.md", fmt.Sprintf(
			"---\nid: %q\nstatus: draft\ntype: research\n---\n\n# %s — Flaky %s\n\n## Problem\n\n%s\n", id, id, id, text))
	}

	out, code := runBriefCmd(t, repo, "playwright", "--base", "main", "a.e2e.ts")
	const hits = "known follow-up: mine:follow-ups/07  Flaky 07\nknown follow-up: mine:follow-ups/08  Flaky 08\n"
	if code != 1 || !strings.HasPrefix(out, hits) || strings.Count(out, "known follow-up:") != 2 {
		t.Errorf("exit = %d, want each hit once and first in:\n%s", code, out)
	}
	if _, err := os.Stat(lastLine(out)); err != nil {
		t.Errorf("last line is not the log: %v\n%s", err, out)
	}
}

// Large: a file missing on base, or a failed build or install, could read as a test result; needs a real checkout.
func TestBrief_BaseNodeToolsMissingFileAndFailures(t *testing.T) {
	t.Parallel()
	record := fakePnpm(t)
	repo := nodeBaseRepo(t)

	for _, args := range [][]string{
		{"-C", "webui", "vitest", "--base", "main", "new.test.ts"},
		{"playwright", "--base", "main", "new.e2e.ts:3"},
	} {
		out, code := runBriefCmd(t, repo, args...)
		if code != 1 || !strings.Contains(out, "the test does not exist on the base: new.") {
			t.Errorf("%v: exit = %d, out:\n%s", args, code, out)
		}
	}
	if _, err := os.Stat(record); err == nil {
		t.Error("installed although no named file is on the base")
	}

	// With one file on the base, the run goes on and the other is still named.
	out, code := runBriefCmd(t, repo, "playwright", "--base", "main", "a.e2e.ts", "new.e2e.ts")
	if code != 0 || !strings.Contains(out, "does not exist on the base: new.e2e.ts") || !strings.Contains(out, "PASS playwright") {
		t.Errorf("mixed: exit = %d, out:\n%s", code, out)
	}

	// A failed build, then a failed install, each on a base of its own.
	testutil.MustGitExported(t, repo, "branch", "-f", "main", "feature")
	out, code = runBriefCmd(t, repo, "playwright", "--base", "main", "a.e2e.ts")
	if code != 2 || !strings.Contains(out, "brief: make web-build failed") {
		t.Errorf("build: exit = %d, out:\n%s", code, out)
	}
	assertOnlyOwnWorktree(t, repo)

	testutil.WriteFile(t, repo, "webui/broken", "")
	testutil.CommitAll(t, repo, "break the install")
	testutil.MustGitExported(t, repo, "branch", "-f", "main", "feature")
	out, code = runBriefCmd(t, repo, "-C", "webui", "vitest", "--base", "main", "a.test.ts")
	if code != 2 || !strings.Contains(out, "brief: pnpm install --frozen-lockfile failed") || !strings.Contains(out, "ERR_PNPM_OUTDATED_LOCKFILE") {
		t.Errorf("install: exit = %d, out:\n%s", code, out)
	}
	assertOnlyOwnWorktree(t, repo)
}
