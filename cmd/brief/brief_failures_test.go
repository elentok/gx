package brief

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/check"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/testutil"
)

func TestBrief_FailuresListsEveryFailureOfTheLatestFailedRun(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	testutil.WriteFile(t, dir, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	var src strings.Builder
	src.WriteString("package tiny\n\nimport \"testing\"\n\n")
	const n = 7 // more than the run report shows with text
	for i := range n {
		fmt.Fprintf(&src, "func TestBad%d(t *testing.T) { t.Errorf(\"cause %d\") }\n", i, i)
	}
	testutil.WriteFile(t, dir, "a_test.go", src.String())

	runOut, code := runBriefCmd(t, dir, "go-test", "./...")
	if code != 1 || !strings.Contains(runOut, "more failures are listed by name only; run `gx brief failures "+lastLine(runOut)+"` for their text") {
		t.Fatalf("run exit = %d, out:\n%s", code, runOut)
	}

	out, code := runBriefCmd(t, dir, "failures")
	if code != 1 {
		t.Fatalf("failures exit = %d, out:\n%s", code, out)
	}
	if !strings.HasPrefix(out, fmt.Sprintf("%d failed", n)) || strings.Contains(out, "listed by name only") {
		t.Errorf("want all %d failures with text, got:\n%s", n, out)
	}
	for i := range n {
		if want := fmt.Sprintf("cause %d", i); !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if lastLine(out) != lastLine(runOut) {
		t.Errorf("last line = %q, want the run's log %q", lastLine(out), lastLine(runOut))
	}

	again, code := runBriefCmd(t, dir, "failures", lastLine(runOut))
	if code != 1 || again != out {
		t.Errorf("failures <log> = %d, want the same report:\n%s", code, again)
	}
}

func TestBrief_FailuresWithATestNamePrintsOneExcerptAndTheRerunLine(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	testutil.WriteFile(t, dir, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, dir, "a_test.go", "package tiny\n\nimport \"testing\"\n\n"+
		"func TestOne(t *testing.T) { t.Errorf(\"cause one\") }\n"+
		"func TestTwo(t *testing.T) { t.Errorf(\"cause two\") }\n")
	runOut, _ := runBriefCmd(t, dir, "go-test", "./...")
	log := lastLine(runOut)

	out, code := runBriefCmd(t, dir, "failures", log, "TestTwo")
	if code != 1 || !strings.Contains(out, "cause two") || strings.Contains(out, "cause one") {
		t.Fatalf("exit = %d, want only TestTwo:\n%s", code, out)
	}
	if !strings.Contains(out, "re-run only the failing tests: gx brief go-test") || !strings.Contains(out, "TestTwo") {
		t.Errorf("no rerun line:\n%s", out)
	}

	out, code = runBriefCmd(t, dir, "failures", log, "TestNope")
	if code != 2 || !strings.Contains(out, "TestNope") {
		t.Errorf("unknown test: exit = %d, out:\n%s", code, out)
	}
}

func TestBrief_FailuresWithAParentNamePrintsItsFailedSubtests(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	testutil.WriteFile(t, dir, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, dir, "a_test.go", "package tiny\n\nimport \"testing\"\n\n"+
		"func TestParent(t *testing.T) {\n"+
		"\tt.Run(\"a\", func(t *testing.T) { t.Errorf(\"cause a\") })\n"+
		"\tt.Run(\"b\", func(t *testing.T) { t.Errorf(\"cause b\") })\n}\n"+
		"func TestOther(t *testing.T) { t.Errorf(\"cause other\") }\n")
	runOut, _ := runBriefCmd(t, dir, "go-test", "./...")
	log := lastLine(runOut)

	for _, name := range []string{"TestParent", "example.com/tiny.TestParent"} {
		out, code := runBriefCmd(t, dir, "failures", log, name)
		if code != 1 || !strings.Contains(out, "cause a") || !strings.Contains(out, "cause b") || strings.Contains(out, "cause other") {
			t.Errorf("%s: exit = %d, want both subtests and not TestOther:\n%s", name, code, out)
		}
	}
	if out, code := runBriefCmd(t, dir, "failures", log, "TestPar"); code != 2 {
		t.Errorf("a name prefix is not a parent: exit = %d, out:\n%s", code, out)
	}
}

func TestBrief_FailuresRerunLineKeepsCDirAndCallerArgs(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	testutil.WriteFile(t, dir, "mod/go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, dir, "mod/a_test.go", "package tiny\n\nimport \"testing\"\n\n"+
		"func TestOne(t *testing.T) { t.Errorf(\"cause one\") }\n"+
		"func TestTwo(t *testing.T) { t.Errorf(\"cause two\") }\n")
	runOut, _ := runBriefCmd(t, dir, "-C", "mod", "go-test", "-count=1", "./...")

	for _, args := range [][]string{{"failures", lastLine(runOut), "TestTwo"}, {"failures", "", "TestTwo"}} {
		out, code := runBriefCmd(t, dir, args...)
		_, rerun, found := strings.Cut(out, "re-run only the failing tests: ")
		rerun, _, _ = strings.Cut(rerun, "\n")
		if code != 1 || !found || !strings.HasPrefix(rerun, "gx brief -C mod go-test -count=1 ") ||
			!strings.Contains(rerun, "TestTwo") || strings.Contains(rerun, "TestOne") {
			t.Errorf("%q: exit = %d, rerun = %q, out:\n%s", args, code, rerun, out)
		}
	}
}

func TestBrief_FailuresRerunLineForAnOldIndexLineHasNoCDir(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	testutil.WriteFile(t, dir, "run.log", `{"Action":"run","Package":"p","Test":"TestOne"}`+"\n"+
		`{"Action":"fail","Package":"p","Test":"TestOne"}`+"\n"+
		`{"Action":"fail","Package":"p"}`+"\n")
	log := filepath.Join(dir, "run.log")
	data := filepath.Join(cmdtest.EnvValue(cmdtest.EnvFor(t), "XDG_DATA_HOME"), "gx")
	writeLines(t, filepath.Join(data, "brief", "index.jsonl"),
		brief.IndexEntry{Tool: "go-test", Args: []string{"-count=1", "./..."}, Dir: dir, Exit: 1, Log: log})

	out, _ := runBriefCmd(t, dir, "failures", log, "TestOne")
	if !strings.Contains(out, "re-run only the failing tests: gx brief go-test -count=1 ") || strings.Contains(out, "--base") {
		t.Errorf("want no -C and no base flags:\n%s", out)
	}
}

func TestBrief_FailuresWithoutAFailedRunCannotRun(t *testing.T) {
	t.Parallel()
	out, code := runBriefCmd(t, t.TempDir(), "failures")
	if code != 2 || !strings.Contains(out, "no failed brief run") {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
}

func TestBrief_FailuresReadsACheckLogByTestName(t *testing.T) {
	t.Parallel()
	log, err := filepath.Abs("../../brief/testdata/check-test.log")
	if err != nil {
		t.Fatal(err)
	}
	out, code := runBriefCmd(t, t.TempDir(), "failures", log)
	if code != 1 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
	for _, want := range []string{
		"TestHealthProcs_FirstCallIsReadingAndWaitGetsTheList", "expected 63.69 to be less than 40",
		"117. Default harness setting", "18. Joined card",
		"pause.e2e.ts.3. Pause reasons and recovery took 152.60s, over the 45s limit",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestBrief_FailuresReadsAChangedModeCheckLogWithoutHeadings(t *testing.T) {
	t.Parallel()
	log, err := filepath.Abs("../../brief/testdata/check-changed-test.log")
	if err != nil {
		t.Fatal(err)
	}
	out, code := runBriefCmd(t, t.TempDir(), "failures", log)
	if code != 1 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
	if strings.Contains(out, "no parsed failures") {
		t.Fatalf("the log was not read as a check log:\n%s", out)
	}
	for _, want := range []string{"3 failed (check)", "  TestAlpha", "  TestStuck", "  TestDelta"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	for _, bad := range []string{"TestAlphaOk", "PASS ", "re-run only", "-go-test.log", "-vitest.log"} {
		if strings.Contains(out, bad) {
			t.Errorf("output holds %q, which is no failure:\n%s", bad, out)
		}
	}
}

func TestBrief_FailuresFindsACheckLogTestByItsShortOrQualifiedName(t *testing.T) {
	t.Parallel()
	changed, err := filepath.Abs("../../brief/testdata/check-changed-test.log")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	shared, manyLog := filepath.Join(dir, "shared.log"), filepath.Join(dir, "many.log")
	testutil.WriteFile(t, dir, "shared.log", "FAIL go-test: 3 failed in 1s\n"+
		"example.com/a\n  TestSame\n        a_test.go:1: one\n  TestRepeat (x3) a_test.go:9\n        a_test.go:9: again\n"+
		"example.com/b\n  TestSame\n        b_test.go:2: two\n")
	many := "FAIL go-test: 22 failed in 1s\nexample.com/m\n"
	for i := range 22 {
		many += fmt.Sprintf("  TestMany%02d\n        m_test.go:1: x\n", i)
	}
	testutil.WriteFile(t, dir, "many.log", many)
	for _, name := range []string{"TestAlpha", "example.com/a.TestAlpha"} {
		out, code := runBriefCmd(t, t.TempDir(), "failures", changed, name)
		if code != 1 {
			t.Fatalf("%s: exit = %d, out:\n%s", name, code, out)
		}
		for _, want := range []string{"1 failed (check)", "TestAlpha a_test.go:12", "-run '^(TestAlpha)$'"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: output lacks %q:\n%s", name, want, out)
			}
		}
		if strings.Contains(out, "TestDelta") {
			t.Errorf("%s: output holds another failure:\n%s", name, out)
		}
	}
	out, _ := runBriefCmd(t, t.TempDir(), "failures", shared, "TestSame")
	for _, want := range []string{"2 failed", "example.com/a", "example.com/b"} {
		if !strings.Contains(out, want) {
			t.Errorf("shared name: output lacks %q:\n%s", want, out)
		}
	}
	if out, _ = runBriefCmd(t, t.TempDir(), "failures", shared, "TestRepeat"); !strings.Contains(out, "TestRepeat (x3) a_test.go:9") {
		t.Errorf("repeat heading lost:\n%s", out)
	}
	out, code := runBriefCmd(t, t.TempDir(), "failures", changed, "TestNope")
	if code != 2 || !strings.Contains(out, "no failure named") || !strings.Contains(out, "example.com/d.TestDelta\n") {
		t.Errorf("unknown name: exit = %d, out:\n%s", code, out)
	}
	if out, code = runBriefCmd(t, t.TempDir(), "failures", manyLog, "TestNope"); code != 2 || !strings.Contains(out, "and 2 more") || strings.Contains(out, "TestMany21") {
		t.Errorf("many names: exit = %d, out:\n%s", code, out)
	}
}

func TestBrief_FailuresAcceptsTheNameFormsGxCheckPrints(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	log := filepath.Join(dir, "forms.log")
	testutil.WriteFile(t, dir, "forms.log", "FAIL go-test: 3 failed in 1s\n"+
		"example.com/m/server\n  TestRepeat (x3) a_test.go:9\n        a_test.go:9: again\n  TestX\n        a_test.go:1: x\n"+
		"example.com/m/other\n  TestOtherThing\n        b_test.go:2: other\n")
	cases := []struct{ name, test, want string }{
		{"heading suffix", "TestRepeat (x3) a_test.go:9", "again"},
		{"count only", "TestRepeat (x3)", "again"},
		{"package last element", "server.TestX", "a_test.go:1: x"},
		{"unique prefix", "TestOth", "b_test.go:2: other"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			out, code := runBriefCmd(t, t.TempDir(), "failures", log, tc.test)
			if code != 1 || !strings.Contains(out, "1 failed") || !strings.Contains(out, tc.want) {
				t.Errorf("exit = %d, want one failure with %q:\n%s", code, tc.want, out)
			}
		})
	}
	out, code := runBriefCmd(t, t.TempDir(), "failures", log, "Test")
	if code != 2 || !strings.Contains(out, "example.com/m/server.TestX") || !strings.Contains(out, "example.com/m/other.TestOtherThing") {
		t.Errorf("ambiguous prefix: exit = %d, out:\n%s", code, out)
	}
}

func TestBrief_FailuresReadsTheFullPerToolLogOfACheckLogFailure(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	testutil.WriteFile(t, dir, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.WriteFile(t, dir, "a_test.go", "package tiny\n\nimport \"testing\"\n\n"+
		"func TestBig(t *testing.T) {\n\tfor i := 0; i < 40; i++ {\n\t\tt.Errorf(\"detail line %d\", i)\n\t}\n}\n")
	runOut, _ := runBriefCmd(t, dir, "go-test", "./...")
	full := lastLine(runOut)

	check := "FAIL go-test: 1 failed in 1s\nexample.com/tiny\n  TestBig a_test.go:7\n"
	for i := range 31 {
		check += fmt.Sprintf("        a_test.go:7: detail line %d\n", i)
	}
	check += "        [9 more lines cut, search the log: " + full + "]\n" + full + "\n"
	testutil.WriteFile(t, dir, "check.log", check)
	checkLog := filepath.Join(dir, "check.log")

	out, code := runBriefCmd(t, dir, "failures", checkLog, "TestBig")
	if code != 1 || strings.Contains(out, "lines cut") || !strings.Contains(out, "detail line 39") {
		t.Errorf("want the untrimmed text: exit = %d:\n%s", code, out)
	}
	if !strings.Contains(out, "re-run only the failing tests") {
		t.Errorf("rerun line lost:\n%s", out)
	}

	if err := os.Remove(full); err != nil {
		t.Fatal(err)
	}
	out, code = runBriefCmd(t, dir, "failures", checkLog, "TestBig")
	if code != 1 || !strings.Contains(out, "9 more lines cut") || strings.Contains(out, "detail line 39") {
		t.Errorf("want the trimmed fallback: exit = %d:\n%s", code, out)
	}
}

func TestBrief_FailuresNamesAPackageFailureWithASpaceAndRerunsIt(t *testing.T) {
	t.Parallel()
	log, err := filepath.Abs("../../brief/testdata/check-package-failed.log")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"example.com/archive package failed": "gx brief go-test example.com/archive -run '^(TestSlow|TestSlow2)$'\n",
		"example.com/boot package failed":    "gx brief go-test example.com/boot\n",
	} {
		out, code := runBriefCmd(t, t.TempDir(), "failures", log, name)
		if code != 1 || !strings.Contains(out, want) || strings.Contains(out, "'package failed'") {
			t.Errorf("%s: exit = %d, want %q in:\n%s", name, code, want, out)
		}
	}
	out, _ := runBriefCmd(t, t.TempDir(), "failures", log)
	if want := "    started and never finished: TestSlow, TestSlow2/sub\n"; !strings.Contains(out, want) {
		t.Errorf("output lacks %q:\n%s", want, out)
	}
}

// indexOf writes a brief index whose entries point at fixture logs and
// returns the directory to run in.
func indexOf(t *testing.T, entries ...brief.IndexEntry) string {
	t.Helper()
	env := cmdtest.EnvFor(t)
	data := filepath.Join(cmdtest.EnvValue(env, "XDG_DATA_HOME"), "gx")
	var lines []any
	for _, e := range entries {
		abs, err := filepath.Abs(filepath.Join("../../brief/testdata", e.Log))
		if err != nil {
			t.Fatal(err)
		}
		e.Log = abs
		lines = append(lines, e)
	}
	writeLines(t, filepath.Join(data, "brief", "index.jsonl"), lines...)
	return testutil.TempRepo(t)
}

func TestBrief_FailuresByFileCountsFindingsPerFileSorted(t *testing.T) {
	t.Parallel()
	repo := indexOf(t, brief.IndexEntry{Tool: "biome", Exit: 1, Log: "biome-byfile.txt"})
	out, code := runBriefCmd(t, repo, "failures", "--by-file")
	if code != 1 {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
	want := "3 src/c.ts\n2 src/a.ts\n1 src/b.ts\n"
	if !strings.Contains(out, want) || strings.Contains(out, "Avoid any") {
		t.Errorf("want %q and no finding text, got:\n%s", want, out)
	}
}

func TestBrief_FailuresRunsListsEveryKindPerCheckRun(t *testing.T) {
	t.Parallel()
	repo := testutil.TempRepo(t)
	cmdtest.RegisterWithTrunk(t, repo, "main")
	checkDir := filepath.Join(cmdtest.EnvValue(cmdtest.EnvFor(t), "XDG_DATA_HOME"), "gx", "check")
	day := recentDay()
	pass := func(second int) check.Record {
		return check.Record{Time: fmt.Sprintf("%sT00:00:%02dZ", day, second), Scope: "changed", Branch: "topic",
			Kinds: []check.KindRecord{{Kind: "test", Status: check.StatusPass, Log: "/logs/pass.log"}}}
	}
	failed := check.Record{Time: day + "T00:00:11Z", Scope: "full", Branch: "main", Exit: 1, Kinds: []check.KindRecord{
		{Kind: "test", Status: check.StatusFail, Log: "/logs/test.log",
			Failed: []string{"TestBroken", "TestSluggish", "TestSluggish"}, Slow: []string{"TestSluggish"}},
		{Kind: "e2e", Status: check.StatusFail, Log: "/logs/e2e.log", Failed: []string{"disk.e2e.ts.1. Disk"}},
		{Kind: "lint", Status: check.StatusFail, Log: "/logs/lint.log"},
		{Kind: "build", Status: check.StatusPass, Log: "/logs/build.log"},
	}}
	var rows []any
	for i := range 10 {
		rows = append(rows, pass(i+1))
	}
	writeLines(t, filepath.Join(checkDir, "p.jsonl"), append(rows, failed)...)
	writeLines(t, filepath.Join(checkDir, "other.jsonl"), pass(59))

	want := day + "T00:00:10Z changed topic PASS\n" +
		day + "T00:00:11Z full main FAIL\n" +
		"  test /logs/test.log\n" +
		"    TestBroken\n" +
		"    TestSluggish (slow)\n" +
		"  e2e /logs/e2e.log\n" +
		"    disk.e2e.ts.1. Disk\n" +
		"  lint /logs/lint.log\n"
	out, code := runBriefCmd(t, repo, "failures", "--runs", "2")
	if code != 0 || out != want {
		t.Errorf("exit = %d, want:\n%s\ngot:\n%s", code, want, out)
	}
	elsewhere := t.TempDir()
	for _, args := range [][]string{
		{"-C", repo, "failures", "--runs", "2"},
		{"failures", "-C", repo, "--runs", "2"},
	} {
		if out, code := runBriefCmd(t, elsewhere, args...); code != 0 || out != want {
			t.Errorf("%v: exit = %d, got:\n%s", args, code, out)
		}
	}
	out, _ = runBriefCmd(t, repo, "failures", "--runs")
	if strings.Contains(out, "00:00:01Z") || !strings.Contains(out, "00:00:02Z") || strings.Contains(out, "00:00:59Z") {
		t.Errorf("default N should list the last 10 runs of p:\n%s", out)
	}
}

func TestBrief_FailuresRunsListsARunWithNoApplicableChecksAsSkip(t *testing.T) {
	t.Parallel()
	repo := testutil.TempRepo(t)
	cmdtest.RegisterWithTrunk(t, repo, "main")
	checkDir := filepath.Join(cmdtest.EnvValue(cmdtest.EnvFor(t), "XDG_DATA_HOME"), "gx", "check")
	day := recentDay()
	writeLines(t, filepath.Join(checkDir, "p.jsonl"), check.Record{
		Time: day + "T00:00:01Z", Scope: "changed", Branch: "topic", Exit: check.ExitNone,
	})

	want := day + "T00:00:01Z changed topic SKIP\n"
	out, code := runBriefCmd(t, repo, "failures", "--runs")
	if code != 0 || out != want {
		t.Errorf("exit = %d, want:\n%s\ngot:\n%s", code, want, out)
	}
}

// recentDay is a day the shared read of check records still returns.
func recentDay() string {
	return time.Now().Add(-48 * time.Hour).UTC().Format("2006-01-02")
}

func TestBrief_FailuresRunsWithoutARecordCannotRun(t *testing.T) {
	t.Parallel()
	repo := testutil.TempRepo(t)
	cmdtest.RegisterWithTrunk(t, repo, "main")
	out, code := runBriefCmd(t, repo, "failures", "--runs")
	if code != 2 || out != "brief: no gx check run recorded for project p\n" {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
}

func TestBrief_FailuresCountsACheckLogAsGxCheckDoes(t *testing.T) {
	t.Parallel()
	const run = "FAIL go-test: 2 failed in 1s\nexample.com/m\n  TestA\n        a_test.go:1: boom\n  TestB\n        a_test.go:2: bang\n"
	slow := func(name string) string {
		return "slow test example.com/m." + name + " took 9.00s, over the 1s limit\n"
	}
	flaky := func(name string) string {
		return "flaky test example.com/m." + name + " failed, then passed when re-run alone\n"
	}
	for _, tc := range []struct {
		name, log string
		code      int
		want, not []string
	}{
		{"failed and slow once", run + slow("TestA"), 1,
			[]string{"2 failed (check)\n", "bang", "slow test example.com/m.TestA took 9.00s"}, []string{"only over"}},
		{"slow only", run + slow("TestS") + slow("TestS"), 1,
			[]string{"3 failed (check): 1 only over the slow limit\n"}, nil},
		{"flaky dropped", run + flaky("TestA"), 1, []string{"1 failed (check)\n", "TestB"}, []string{"TestA"}},
		{"flaky and slow stays slow", run + flaky("TestA") + slow("TestA"), 1,
			[]string{"2 failed (check): 1 only over the slow limit\n"}, []string{"boom"}},
		{"all cleared", run + flaky("TestA") + flaky("TestB"), 0, []string{"no failures in "}, []string{"TestA"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			testutil.WriteFile(t, dir, "test.log", tc.log)
			out, code := runBriefCmd(t, dir, "failures", filepath.Join(dir, "test.log"))
			if code != tc.code {
				t.Errorf("exit = %d, want %d:\n%s", code, tc.code, out)
			}
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("output lacks %q:\n%s", want, out)
				}
			}
			for _, not := range tc.not {
				if strings.Contains(out, not) {
					t.Errorf("output holds %q:\n%s", not, out)
				}
			}
		})
	}
}

func TestBrief_FailuresCountsEveryFailureOfTheBriefLogsACheckLogNames(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	var events strings.Builder
	for i := range 30 {
		for _, action := range []string{"run", "output", "fail"} {
			fmt.Fprintf(&events, "{\"Action\":%q,\"Package\":\"example.com/m\",\"Test\":\"TestMany%02d\",\"Output\":\"boom\\n\"}\n", action, i)
		}
	}
	events.WriteString("{\"Action\":\"fail\",\"Package\":\"example.com/m\"}\n")
	many, gone := filepath.Join(dir, "1-go-test.log"), filepath.Join(dir, "2-go-test.log")
	testutil.WriteFile(t, dir, "1-go-test.log", events.String())
	testutil.WriteFile(t, dir, "test.log", "FAIL go-test: 30 failed in 1s\n30 tests failed with the same cause:\n  boom\n"+many+
		"\nFAIL go-test: 1 failed in 1s\nexample.com/n\n  TestGone\n        b_test.go:1: x\n"+gone+"\n")

	out, code := runBriefCmd(t, dir, "failures", filepath.Join(dir, "test.log"))

	if code != 1 || !strings.Contains(out, "31 failed (check)\n") || !strings.Contains(out, "TestMany29") || !strings.Contains(out, "TestGone") {
		t.Errorf("want 30 brief-log failures and the fallback one: exit = %d:\n%s", code, out)
	}
}

func TestBrief_FailuresSaysSoWhenALogFailedButNothingParsed(t *testing.T) {
	t.Parallel()
	log, err := filepath.Abs("../../brief/testdata/check-failed-unparsed.log")
	if err != nil {
		t.Fatal(err)
	}
	out, code := runBriefCmd(t, t.TempDir(), "failures", log)
	if code != 1 || !strings.Contains(out, "failed but no parsed failures") || !strings.Contains(out, "exit status 1") || strings.Contains(out, "no failures in") {
		t.Fatalf("exit = %d, out:\n%s", code, out)
	}
}

func TestBrief_FailuresNeedsANonZeroFailedCount(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, log, want string
		code            int
	}{
		{"zero", "12 passed, 0 failed\n", "no failures in", 0},
		{"one", "1 failed\n", "failed but no parsed failures", 1},
		{"ten", "10 failed\n", "failed but no parsed failures", 1},
		{"fail line", "FAIL\n", "failed but no parsed failures", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			testutil.WriteFile(t, dir, "run.log", tt.log)
			out, code := runBriefCmd(t, dir, "failures", filepath.Join(dir, "run.log"))
			if code != tt.code || !strings.Contains(out, tt.want) {
				t.Errorf("exit = %d, want %d and %q:\n%s", code, tt.code, tt.want, out)
			}
		})
	}
}
