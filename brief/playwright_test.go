package brief

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestPlaywrightParse_KeepsOnlyTheFirstErrorOfEachFailure(t *testing.T) {
	out := `Running 4 tests using 3 workers
[chromium] › epics.e2e.ts:12:5 › 2. Epic looks right
  1) [chromium] › epics.e2e.ts:12:5 › 2. Epic looks right ──────────

    Error: expect(locator).toBeVisible() failed

    Locator: getByText('x')
    Expected: visible

    Call log:
      - waiting for getByText('x')

      14 |   await a
    > 15 |   await expect(x).toBeVisible()
         |                   ^
        at /repo/webui/e2e/epics.e2e.ts:15:5

  1 failed
    [chromium] › epics.e2e.ts:12:5 › 2. Epic looks right
  3 passed (4.2s)
`
	got := Playwright{}.Parse([]byte(out), 1)
	if got.Units != 4 || got.Summary != "4 tests" {
		t.Errorf("units, summary = %d, %q, want 4, \"4 tests\"", got.Units, got.Summary)
	}
	if len(got.Failures) != 1 {
		t.Fatalf("failures = %+v, want one", got.Failures)
	}
	f := got.Failures[0]
	want := "Error: expect(locator).toBeVisible() failed\n\nLocator: getByText('x')\nExpected: visible"
	if f.Location != "epics.e2e.ts" || f.Name != "2. Epic looks right" || f.Text != want {
		t.Errorf("failure = %+v, want text %q", f, want)
	}
	if step := "> 15 |   await expect(x).toBeVisible()"; f.Step != step || f.FailLine != "epics.e2e.ts:15" {
		t.Errorf("step, line = %q, %q, want %q", f.Step, f.FailLine, step)
	}
}

func TestPlaywrightParse_KeepsTheLastBlockerLineOfTheCallLog(t *testing.T) {
	const head = `Running 1 test using 1 worker
  1) [chromium] › a.e2e.ts:12:5 › 1. T ──────────

    TimeoutError: locator.click: Timeout 20000ms exceeded.
    Call log:
      - waiting for getByRole('button')
        2 × waiting for element to be visible, enabled and stable
          - element is not visible
          - <span data-part="badge" class="css-ws3h15">1</span> from <aside data-open="true" class="css-167y1rf" aria-label="Sidebar">…</aside> subtree intercepts pointer events
        - retrying click action

      14 |   await a
    > 15 |   await b.click()
         |           ^
        at /repo/webui/e2e/a.e2e.ts:15:5

  1 failed
`
	f := Playwright{}.Parse([]byte(head), 1).Failures[0]
	want := `<span data-part="badge"…</span> from <aside data-open="true" aria-label="Sidebar">…</aside> subtree intercepts pointer events`
	if strings.Contains(f.Blocker, "class=") || !strings.HasSuffix(f.Blocker, "subtree intercepts pointer events") {
		t.Errorf("blocker = %q, want the last blocker line without class attributes, like %q", f.Blocker, want)
	}
	if f.Text != "TimeoutError: locator.click: Timeout 20000ms exceeded." || f.Step != "> 15 |   await b.click()" {
		t.Errorf("text, step = %q, %q, want them unchanged", f.Text, f.Step)
	}
	none := strings.Replace(head, "intercepts pointer events", "is fine", 1)
	none = strings.Replace(none, "element is not visible", "waiting for element to be visible, enabled and stable", 1)
	got := Playwright{}.Parse([]byte(none), 1).Failures[0].Blocker
	if got != "" {
		t.Errorf("blocker = %q, want none without a blocker line", got)
	}
}

func TestPlaywrightParse_TwoFailedFlowsAreBothListedWithTheirFailingStep(t *testing.T) {
	out := `Running 3 tests using 2 workers
  1) [chromium] › a.e2e.ts:12:5 › 1. First flow ──────────

    Error: expect(locator).toBeVisible() failed

    Locator: getByText('x')

    Call log:
      - waiting for getByText('x')

      14 |   await a
    > 15 |   await expect(x).toBeVisible()
         |                   ^
        at /repo/webui/e2e/a.e2e.ts:15:5

  2) [chromium] › b.e2e.ts:20:5 › 2. Second flow ──────────

    Error: expect(locator).toHaveText() failed

    Locator: getByRole('heading')

    Call log:
      - waiting for getByRole('heading')

      21 |   await b
    > 22 |   await expect(y).toHaveText('z')
         |                   ^
        at /repo/webui/e2e/b.e2e.ts:22:5

  2 failed
    [chromium] › a.e2e.ts:12:5 › 1. First flow
    [chromium] › b.e2e.ts:20:5 › 2. Second flow
  1 passed (4.2s)
`
	got := Playwright{}.Parse([]byte(out), 1)
	var buf bytes.Buffer
	report(Playwright{}, Options{Out: &buf}, got, []byte(out), indexEntry{Exit: 1, Log: "/logs/pw.log"})
	for _, want := range []string{"1. First flow", "2. Second flow", "toBeVisible", "toHaveText", "/logs/pw.log"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("report lacks %q:\n%s", want, buf.String())
		}
	}
	if !strings.Contains(buf.String(), "step: > 15 |   await expect(x)") || !strings.Contains(buf.String(), "step: > 22 |   await expect(y)") {
		t.Errorf("report lacks the failing step lines:\n%s", buf.String())
	}
}

// The stack frame wins over the code frame, which a helper file can own.
func TestPlaywrightParse_LongErrorStillReportsTheStepAndFailingLine(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("    detail line\n", maxUnitLines*2)
	for name, tc := range map[string]struct{ frame, stack, want string }{
		"stack frame": {
			frame: "    > 15 |   await expect(x).toBeVisible()",
			stack: "        at /repo/webui/e2e/a.e2e.ts:15:5\n",
			want:  "  failed at: a.e2e.ts:15\n",
		},
		"helper code frame": {
			frame: "    > 90 |   await expect(x).toBeVisible()",
			stack: "        at open (/repo/webui/e2e/helpers.ts:90:3)\n        at /repo/webui/e2e/a.e2e.ts:17:5\n",
			want:  "  failed at: a.e2e.ts:17\n",
		},
		"code frame only": {
			frame: "    > 15 |   await expect(x).toBeVisible()",
			want:  "  failed at: a.e2e.ts:15\n",
		},
		"only another file's frames": {
			frame: "    > 90 |   await expect(x).toBeVisible()",
			stack: "        at /repo/webui/e2e/helpers.ts:90:3\n",
			want:  "  at: a.e2e.ts:12\n",
		},
		"no frame": {want: "  at: a.e2e.ts:12\n"},
	} {
		out := "  1) [chromium] › a.e2e.ts:12:5 › 1. T ──────────\n\n    Error: boom\n" + long +
			"\n" + tc.frame + "\n" + tc.stack + "\n  1 failed\n"
		got := Playwright{}.Parse([]byte(out), 1)
		got.Refs = map[string]FailureRef{"a.e2e.ts.1. T": {Line: "a.e2e.ts:12"}}
		report := runReport(got, 1)
		if !strings.Contains(report, "lines cut") || !strings.Contains(report, tc.want) {
			t.Errorf("%s: want a cut text and %q:\n%s", name, tc.want, report)
		}
		if tc.frame != "" && !strings.Contains(report, "    step: "+strings.TrimSpace(tc.frame)+"\n") {
			t.Errorf("%s: report lacks the step:\n%s", name, report)
		}
		if strings.Count(report, " at: ") != 1 {
			t.Errorf("%s: want exactly one location line:\n%s", name, report)
		}
	}
}

func TestReport_PlaywrightDoesNotMergeFailuresThatDifferOnlyByStep(t *testing.T) {
	t.Parallel()
	var o Outcome
	for i := range maxFullUnits + 1 {
		o.Failures = append(o.Failures, Unit{Location: "a.e2e.ts", Name: fmt.Sprintf("%d. T", i), Text: "Error: boom", Step: fmt.Sprintf("> %d | x", i)})
	}
	if got := runReport(o, 1); strings.Contains(got, "same cause") {
		t.Errorf("different steps must not share a cause:\n%s", got)
	}
	for i := range o.Failures {
		o.Failures[i].Step = "> 7 | x"
	}
	if got := runReport(o, 1); !strings.Contains(got, "same cause") || !strings.Contains(got, "  step: > 7 | x\n") {
		t.Errorf("a shared cause must keep its step:\n%s", got)
	}
}

func TestPlaywrightParse_ListModeReturnsOneNumberedTitlePerFlow(t *testing.T) {
	out := `Listing tests:
  [chromium] › design.e2e.ts:12:5 › 5. Allow once
  [chromium] › design.e2e.ts:30:5 › 13. All-defaulted round
Total: 2 tests in 1 file
`
	got := Playwright{}.Parse([]byte(out), 0)
	want := []string{"5. Allow once", "13. All-defaulted round"}
	if !slices.Equal(got.Listing, want) {
		t.Errorf("listing = %q, want %q", got.Listing, want)
	}
}

// A failure whose block has no parsable heading is still named in the list
// under "N failed", so the record must keep it.
func TestPlaywrightParse_FailureListNamesFailuresWithoutAHeading(t *testing.T) {
	out := `Running 4 tests using 3 workers
  1) [chromium] › epics.e2e.ts:12:5 › 2. Epic looks right ──────────

    Error: boom

  3 failed
    [chromium] › epics.e2e.ts:12:5 › 2. Epic looks right
    [chromium] › pause.e2e.ts:30:1 › 7. Pause works
    [chromium] › queue.e2e.ts:8:3 › 9. Queue empties
  1 passed (4.2s)
`
	got := Playwright{}.Parse([]byte(out), 1)

	var names []string
	for _, f := range got.Failures {
		names = append(names, f.Location+"|"+f.Name)
	}
	want := []string{"epics.e2e.ts|2. Epic looks right", "pause.e2e.ts|7. Pause works", "queue.e2e.ts|9. Queue empties"}
	if !slices.Equal(names, want) {
		t.Errorf("failures = %q, want %q", names, want)
	}
	if got.Units != 4 {
		t.Errorf("units = %d, want 4", got.Units)
	}
}

func TestPlaywrightParse_NoTestsFoundIsEmpty(t *testing.T) {
	if got := (Playwright{}).Parse([]byte("Error: No tests found\n"), 1); got.Units != 0 || len(got.Failures) != 0 {
		t.Errorf("outcome = %+v, want empty", got)
	}
}

func TestPlaywrightReport_NoTestsFoundUnderCHintsAtRelativePaths(t *testing.T) {
	var buf bytes.Buffer
	report(Playwright{}, Options{Out: &buf, CDir: "webui"}, Outcome{}, []byte("Error: No tests found\n"), indexEntry{Exit: 1, Log: "LOG"})
	if got := buf.String(); !strings.Contains(got, "relative to the -C directory (webui)") {
		t.Errorf("no hint:\n%s", got)
	}
	buf.Reset()
	report(Playwright{}, Options{Out: &buf}, Outcome{}, []byte("Error: No tests found\n"), indexEntry{Exit: 1, Log: "LOG"})
	if strings.Contains(buf.String(), "hint:") {
		t.Errorf("hint without -C:\n%s", buf.String())
	}
}

func TestSnapshotExcerpt_IncludesCauseLinesBesideTheLocatorLines(t *testing.T) {
	failure := "Error: expect(locator).toBeVisible()\nLocator: getByText('Done')"
	snap := "- alert: \"Saving stopped: disk full\"\n- text \"Done\"\n- button \"Close\""
	got := snapshotExcerpt(failure, snap)
	want := []string{`- text "Done"`, `- alert: "Saving stopped: disk full"`}
	if !slices.Equal(got, want) {
		t.Errorf("excerpt = %q, want %q", got, want)
	}
	// Without a locator the start of the page shows, and the cause line in it
	// is not repeated.
	want = []string{`- alert: "Saving stopped: disk full"`, `- text "Done"`, `- button "Close"`}
	if got := snapshotExcerpt("Error: boom", snap); !slices.Equal(got, want) {
		t.Errorf("without a locator, excerpt = %q, want %q", got, want)
	}
}

func playwrightDir(t *testing.T, config bool) string {
	t.Helper()
	origBuild, origList := buildWeb, listTests
	t.Cleanup(func() { buildWeb, listTests = origBuild, origList })
	listTests = func([]string, string, string, []string, string) error {
		t.Error("listed the tests without a bare flow number")
		return errors.New("unexpected listing")
	}
	root := t.TempDir()
	dir := filepath.Join(root, "webui")
	for _, p := range []string{filepath.Join(root, ".git"), filepath.Join(dir, "node_modules", ".bin"), filepath.Join(dir, "e2e")} {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	files := []string{filepath.Join(dir, "node_modules", ".bin", "playwright")}
	if config {
		files = append(files, filepath.Join(dir, playwrightConfig))
	}
	for _, f := range files {
		if err := os.WriteFile(f, nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestPlaywrightPlan_AddsConfigAndLineReporter(t *testing.T) {
	dir := playwrightDir(t, true)
	os.MkdirAll(filepath.Join(dir, "dist"), 0o755)
	os.WriteFile(filepath.Join(dir, "dist", "index.html"), nil, 0o644)
	buildWeb = func([]string, string, <-chan struct{}) error {
		t.Fatal("built although dist/index.html exists")
		return nil
	}

	inv, err := Playwright{}.Plan(nil, dir, []string{"--reporter=list", "epics.e2e.ts", "-g", "^2\\."})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"test", "--reporter=line,json", "-c", playwrightConfig, "epics.e2e.ts", "-g", "^2\\."}
	if !slices.Equal(inv.Argv, want) {
		t.Errorf("argv = %v, want %v", inv.Argv, want)
	}
	if inv.ReportFile == "" || !slices.Contains(inv.Env, "PLAYWRIGHT_JSON_OUTPUT_NAME="+inv.ReportFile) {
		t.Errorf("report file %q, env %v: want the json reporter's output named", inv.ReportFile, inv.Env)
	}
	if !strings.Contains(inv.Note, "replaced") {
		t.Errorf("note = %q, want a replaced-reporter note", inv.Note)
	}
}

func TestPlaywrightPlan_HelpPrintsUsageInsteadOfRunningTheSuite(t *testing.T) {
	dir := playwrightDir(t, true)
	for _, flag := range []string{"--help", "-h"} {
		_, err := Playwright{}.Plan(nil, dir, []string{flag})
		if err == nil || !strings.Contains(err.Error(), "usage: gx brief -C webui playwright") {
			t.Errorf("%s: err = %v, want usage", flag, err)
		}
	}
}

func TestPlaywrightPlan_NoTestFileIsRefusedUnlessAllOrList(t *testing.T) {
	dir := playwrightDir(t, true)
	os.MkdirAll(filepath.Join(dir, "dist"), 0o755)
	os.WriteFile(filepath.Join(dir, "dist", "index.html"), nil, 0o644)

	for _, args := range [][]string{nil, {"--workers", "2"}} {
		_, err := Playwright{}.Plan(nil, dir, args)
		if err == nil || !strings.Contains(err.Error(), "--all") {
			t.Errorf("args %v: err = %v, want a refusal naming --all", args, err)
		}
	}

	inv, err := Playwright{}.Plan(nil, dir, []string{"--all"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"test", "--reporter=line,json", "-c", playwrightConfig}; !slices.Equal(inv.Argv, want) {
		t.Errorf("--all argv = %v, want %v", inv.Argv, want)
	}

	inv, err = Playwright{}.Plan(nil, dir, []string{"--list"})
	if err != nil {
		t.Fatalf("--list: %v", err)
	}
	if !slices.Contains(inv.Argv, "--list") {
		t.Errorf("--list argv = %v, want --list kept", inv.Argv)
	}
}

// listReport is a --list JSON report: a file suite with flat tests, a plain
// describe and a numbered describe with a nested one.
const listReport = `{"suites":[{"title":"stats.e2e.ts",
  "specs":[{"title":"184. Live ledger (and 182. burn)"},{"title":"157. x; 69. design y"}],
  "suites":[
    {"title":"phone","specs":[{"title":"57. Stats"}]},
    {"title":"76. Disk","specs":[{"title":"wide"}],"suites":[{"title":"small","specs":[{"title":"narrow (x)"}]}]}]}]}`

// listedFlows are the title parts of each test of listReport.
var listedFlows = [][]string{
	{"184. Live ledger (and 182. burn)"},
	{"157. x; 69. design y"},
	{"phone", "57. Stats"},
	{"76. Disk", "wide"},
	{"76. Disk", "small", "narrow (x)"},
}

func TestPlaywrightPlan_BareFlowNumbersSelectTheListedFlows(t *testing.T) {
	dir := playwrightDir(t, true)
	os.MkdirAll(filepath.Join(dir, "dist"), 0o755)
	os.WriteFile(filepath.Join(dir, "dist", "index.html"), nil, 0o644)
	var listArgv []string
	listTests = func(_ []string, _, _ string, argv []string, report string) error {
		listArgv = argv
		return os.WriteFile(report, []byte(listReport), 0o644)
	}

	tests := []struct {
		name      string
		nums      []string
		want      []int // indexes into listedFlows
		unmatched string
	}{
		{"inside a describe", []string{"57"}, []int{2}, ""},
		{"a numbered describe", []string{"76"}, []int{3, 4}, ""},
		{"several", []string{"184", "57"}, []int{0, 2}, ""},
		{"unmatched among matched", []string{"57", "998", "999"}, nil, "998 999"},
		{"only in the middle of a title", []string{"69"}, nil, "69"},
		{"with --list", []string{"--list", "999"}, nil, "999"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"stats.e2e.ts", "--workers", "2"}, tc.nums...)
			inv, err := Playwright{}.Plan(nil, dir, args)
			if tc.unmatched != "" {
				if err == nil || !strings.HasSuffix(err.Error(), "match flow number "+tc.unmatched) {
					t.Fatalf("err = %v, want a refusal naming %s", err, tc.unmatched)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			wantList := []string{"test", "--list", "--reporter=json", "-c", playwrightConfig, "stats.e2e.ts", "--workers", "2"}
			if !slices.Equal(listArgv, wantList) {
				t.Errorf("listing argv = %q, want %q", listArgv, wantList)
			}
			head := []string{"test", "--reporter=line,json", "-c", playwrightConfig, "stats.e2e.ts", "--workers", "2", "-g"}
			if len(inv.Argv) != len(head)+1 || !slices.Equal(inv.Argv[:len(head)], head) {
				t.Fatalf("argv = %q, want %q and a pattern", inv.Argv, head)
			}
			re := regexp.MustCompile(inv.Argv[len(head)])
			// Playwright matches -g against the project, file and titles joined
			// by spaces (no ":line:col"), or by " › " in other versions.
			for i, titles := range listedFlows {
				for _, s := range []string{
					"chromium stats.e2e.ts " + strings.Join(titles, " "),
					"[chromium] › stats.e2e.ts:245:3 › " + strings.Join(titles, " › "),
				} {
					if got, want := re.MatchString(s), slices.Contains(tc.want, i); got != want {
						t.Errorf("pattern %q on %q: match = %v, want %v", re, s, got, want)
					}
				}
			}
		})
	}
}

func TestPlaywrightPlan_AFailedListingIsNotAnUnmatchedNumber(t *testing.T) {
	dir := playwrightDir(t, true)
	listTests = func([]string, string, string, []string, string) error {
		return errors.New("playwright test --list failed: SyntaxError")
	}
	_, err := Playwright{}.Plan(nil, dir, []string{"a.e2e.ts", "57"})
	if err == nil || !strings.Contains(err.Error(), "SyntaxError") || strings.Contains(err.Error(), "match flow number") {
		t.Errorf("err = %v, want the listing's own failure", err)
	}
}

func TestReadSpecs_KeepsTheTitlePartsOfNestedSuites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "r.json")
	if err := os.WriteFile(path, []byte(listReport), 0o644); err != nil {
		t.Fatal(err)
	}
	var got [][]string
	for _, sp := range readSpecs(path) {
		got = append(got, sp.titles)
	}
	if !slices.EqualFunc(got, listedFlows, slices.Equal) {
		t.Errorf("titles = %q, want %q", got, listedFlows)
	}
}

func TestFlowNumbersToGrep(t *testing.T) {
	const grep = `(?:\.tsx?|›) 69\. A$`
	list := func([]string) ([]reportSpec, error) {
		return []reportSpec{
			{name: "69. A", titles: []string{"69. A"}},
			{name: "75. B", titles: []string{"75. B"}},
		}, nil
	}
	tests := []struct {
		name    string
		args    []string
		want    []string
		wantErr bool
	}{
		{"number after a boolean flag is a flow", []string{"--headed", "69"}, []string{"--headed", "-g", grep}, false},
		{"number after a value flag stays", []string{"--workers", "2"}, []string{"--workers", "2"}, false},
		{"file path plus one number", []string{"agents-session.e2e.ts", "75"}, []string{"agents-session.e2e.ts", "-g", `(?:\.tsx?|›) 75\. B$`}, false},
		{"no numbers leaves args alone", []string{"a.e2e.ts", "-g", "x"}, []string{"a.e2e.ts", "-g", "x"}, false},
		{"numbers mixed with -g", []string{"69", "-g", "x"}, nil, true},
		{"numbers mixed with --grep", []string{"--grep", "x", "69"}, nil, true},
		{"numbers mixed with --grep=", []string{"69", "--grep=x"}, nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := flowNumbersToGrep(tc.args, list)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPlaywrightPlan_PassesAFileLocationAndRefusesBareText(t *testing.T) {
	dir := playwrightDir(t, true)
	os.MkdirAll(filepath.Join(dir, "dist"), 0o755)
	os.WriteFile(filepath.Join(dir, "dist", "index.html"), nil, 0o644)

	for _, args := range [][]string{
		{"a.e2e.ts:148"},
		{"a.e2e.ts:148:3"},
		{"a.e2e.ts", "--project", "chromium", "-g", "a title", "--debug", "inspector"},
	} {
		inv, err := Playwright{}.Plan(nil, dir, args)
		if err != nil {
			t.Errorf("args %q: %v", args, err)
			continue
		}
		if want := append([]string{"test", "--reporter=line,json", "-c", playwrightConfig}, args...); !slices.Equal(inv.Argv, want) {
			t.Errorf("argv = %q, want %q", inv.Argv, want)
		}
	}
	for _, args := range [][]string{
		{"a.e2e.ts", "Disk banner"},
		{"--workers=2", "Disk banner", "a.e2e.ts"},
		{"--headed", "Disk banner", "a.e2e.ts"},
		{"--all", "Disk banner"},
	} {
		_, err := Playwright{}.Plan(nil, dir, args)
		if err == nil || !strings.Contains(err.Error(), `"Disk banner"`) || !strings.Contains(err.Error(), "-g") {
			t.Errorf("args %q: err = %v, want a refusal of the title naming -g", args, err)
		}
	}
}

func TestReport_PlaywrightPrintsTheRerunLine(t *testing.T) {
	var buf bytes.Buffer
	o := Outcome{Failures: []Unit{{Location: "a.e2e.ts", Name: "7. T"}}}
	report(Playwright{}, Options{Out: &buf, CDir: "webui", Args: []string{"a.e2e.ts", "7"}}, o, nil, indexEntry{Exit: 1, Log: "LOG"})
	want := `re-run only the failing tests: gx brief -C webui playwright a.e2e.ts -g '(?:\.tsx?|›) 7\. T$'` + "\n"
	if got := buf.String(); !strings.Contains(got, want) {
		t.Errorf("report lacks %q:\n%s", want, got)
	}
}

func TestPlaywrightPlan_BuildsWebOnlyWhenDistIsMissing(t *testing.T) {
	dir := playwrightDir(t, true)
	var builtAt string
	var builtEnv []string
	buildWeb = func(env []string, root string, _ <-chan struct{}) error {
		builtAt, builtEnv = root, env
		return nil
	}

	env := []string{"PATH=/fake/bin"}
	if _, err := (Playwright{}).Plan(env, dir, []string{"a.e2e.ts"}); err != nil {
		t.Fatal(err)
	}
	if builtAt != filepath.Dir(dir) {
		t.Errorf("built at %q, want the git root %q", builtAt, filepath.Dir(dir))
	}
	if !slices.Equal(builtEnv, env) {
		t.Errorf("built with env %v, want %v", builtEnv, env)
	}
}

func TestPlaywrightReadReport_KeysDurationsLikeFailureNames(t *testing.T) {
	report := `{"suites":[{"title":"epics.e2e.ts","file":"epics.e2e.ts","specs":[
	  {"title":"2. Epic looks right","file":"epics.e2e.ts","tests":[{"results":[{"duration":1200.4}]}]}],
	  "suites":[{"title":"queue","file":"epics.e2e.ts","specs":[
	  {"title":"3. Flaky","file":"epics.e2e.ts","tests":[{"results":[{"duration":100},{"duration":50}]},{"results":[{"duration":70}]}]},
	  {"title":"3. Flaky","file":"epics.e2e.ts","tests":[{"results":[{"duration":90}]}]}]}]}]}`
	path := filepath.Join(t.TempDir(), "report.json")
	if err := os.WriteFile(path, []byte(report), 0o644); err != nil {
		t.Fatal(err)
	}
	got, runs := Playwright{}.ReadReport(path)
	want := map[string]int64{
		"epics.e2e.ts.2. Epic looks right": 1200,
		"epics.e2e.ts.queue › 3. Flaky":    100,
	}
	if !maps.Equal(got, want) {
		t.Errorf("durations = %v, want %v", got, want)
	}
	wantRuns := map[string]int{"epics.e2e.ts.2. Epic looks right": 1, "epics.e2e.ts.queue › 3. Flaky": 4}
	if !maps.Equal(runs, wantRuns) {
		t.Errorf("runs = %v, want %v", runs, wantRuns)
	}
	if d, _ := (Playwright{}).ReadReport(filepath.Join(t.TempDir(), "missing.json")); d != nil {
		t.Error("a missing report must yield nil")
	}
}

func TestReport_PlaywrightGroupsRepeatsOfOneFailure(t *testing.T) {
	t.Parallel()
	var o Outcome
	for i := range maxFullUnits + 1 {
		o.Failures = append(o.Failures, Unit{Location: "a.e2e.ts", Name: "1. T", Text: fmt.Sprintf("Error: chat %d", i), Step: "> 7 | x", FailLine: "a.e2e.ts:7"})
	}
	for _, text := range []string{"differing", "equal"} {
		got := runReport(o, 1)
		if !strings.Contains(got, "1. T (x6)\n    Error: chat 0\n") || strings.Contains(got, "chat 1") || strings.Contains(got, "same cause") {
			t.Errorf("%s texts: want one block (x6) with the first text:\n%s", text, got)
		}
		for i := range o.Failures {
			o.Failures[i].Text = "Error: chat 0"
		}
	}
	o.Failures[1].Step = "> 9 | y"
	o.Failures[2].FailLine = "a.e2e.ts:8"
	if got := runReport(o, 1); !strings.Contains(got, "(x4)") || strings.Count(got, "  1. T") != 3 {
		t.Errorf("a different step or line must stay apart:\n%s", got)
	}
}

func TestReport_PlaywrightPrintsTheBlockerBesideTheStepAndKeepsItsEnding(t *testing.T) {
	t.Parallel()
	long := "<div>" + strings.Repeat("x", maxLineChars) + "</div> subtree intercepts pointer events"
	u := Unit{Location: "a.e2e.ts", Name: "1. T", Text: strings.Repeat("e\n", 20), Step: "> 7 | x", FailLine: "a.e2e.ts:7", Blocker: long}
	got := runReport(Outcome{Failures: []Unit{u}}, 1)
	var line string
	for l := range strings.SplitSeq(got, "\n") {
		if strings.Contains(l, "blocked by:") {
			line = l
		}
	}
	if !strings.HasSuffix(line, "subtree intercepts pointer events") || len([]rune(line)) > maxLineChars+30 || !strings.Contains(line, "…") {
		t.Errorf("blocker line = %q, want a cut middle and the blocker words at the end", line)
	}
	o := Outcome{}
	for i := range 3 {
		r := u
		r.Blocker = fmt.Sprintf("<b%d></b> intercepts pointer events", i)
		o.Failures = append(o.Failures, r)
	}
	if got := runReport(o, 1); !strings.Contains(got, "1. T (x3)") {
		t.Errorf("repeats differing only in the blocker must be one block:\n%s", got)
	}
}

func TestReport_PlaywrightSlowestShowsTheRunCountAndMax(t *testing.T) {
	t.Parallel()
	got := runReport(Outcome{Units: 2, Summary: "2 tests",
		TestDurations: map[string]int64{"a.1": 12000, "a.2": 1500},
		TestRuns:      map[string]int{"a.1": 3, "a.2": 1}}, 0)
	if want := "x3, max 12.0s  a.1\n1.5s  a.2\n"; !strings.Contains(got, want) {
		t.Errorf("report lacks %q:\n%s", want, got)
	}
}

func runReport(o Outcome, exit int, args ...string) string {
	var buf bytes.Buffer
	report(Playwright{}, Options{Out: &buf, Args: args}, o, nil, indexEntry{Exit: exit, Log: "LOG"})
	return buf.String()
}

func TestReport_PlaywrightPrintsTheSlowestFiveOnPassAndFail(t *testing.T) {
	d := map[string]int64{}
	for i := 1; i <= 7; i++ {
		d[fmt.Sprintf("a.e2e.ts.%d. T", i)] = int64(i) * 1000
	}
	pass := runReport(Outcome{Units: 7, Summary: "7 tests", TestDurations: d}, 0)
	want := "PASS playwright: 7 tests in 0s\nslowest tests:\n7.0s  a.e2e.ts.7. T\n6.0s  a.e2e.ts.6. T\n5.0s  a.e2e.ts.5. T\n4.0s  a.e2e.ts.4. T\n3.0s  a.e2e.ts.3. T\nLOG\n"
	if pass != want {
		t.Errorf("pass report:\n%s\nwant:\n%s", pass, want)
	}
	fail := runReport(Outcome{Failures: []Unit{{Location: "a.e2e.ts", Name: "7. T"}}, TestDurations: d}, 1)
	if !strings.Contains(fail, "7.0s  a.e2e.ts.7. T\n") || !strings.HasSuffix(fail, "LOG\n") {
		t.Errorf("fail report lacks the slowest tests:\n%s", fail)
	}
	few := runReport(Outcome{Units: 2, Summary: "2 tests", TestDurations: map[string]int64{"a.1": 500, "a.2": 1500}}, 0)
	if strings.Count(few, "s  a.") != 2 || !strings.Contains(few, "1.5s  a.2\n0.5s  a.1\n") {
		t.Errorf("fewer than five tests must all print:\n%s", few)
	}
	if none := runReport(Outcome{Units: 2, Summary: "2 tests"}, 0); strings.Contains(none, "s  ") {
		t.Errorf("no durations must print no lines:\n%s", none)
	}
}

func TestReport_PlaywrightPrintsMatchingSnapshotLinesOnFailureOnly(t *testing.T) {
	text := "Error: expect(locator).toBeVisible()\nLocator: getByRole('region', { name: 'Session failure' })\nExpected: visible"
	snapshot := "- main:\n  - button \"Dismiss\"\n  - region \"Session failure\"\n  - heading \"Other\""
	u := Unit{Location: "e2e/a.e2e.ts", Name: "1. T", Text: text}
	o := Outcome{Failures: []Unit{u}, Contexts: map[string]string{"a.e2e.ts.1. T": snapshot}}
	got := runReport(o, 1)
	if !strings.Contains(got, "    - region \"Session failure\"\n") || strings.Contains(got, "Other") || strings.Contains(got, "Dismiss") {
		t.Errorf("snapshot excerpt wrong:\n%s", got)
	}
	if pass := runReport(Outcome{Units: 1, Summary: "1 tests", Contexts: o.Contexts}, 0); strings.Contains(pass, "Session failure") {
		t.Errorf("a pass must print no snapshot:\n%s", pass)
	}
	o.Contexts = nil
	if got := runReport(o, 1); strings.Contains(got, "snapshot") {
		t.Errorf("no error-context.md must print no snapshot block:\n%s", got)
	}
}

func TestReport_PlaywrightKeepsTheWholeExpectBlockAndPrintsTheSnapshotOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	failure := func(text string) Outcome {
		return Outcome{
			Failures: []Unit{{Location: "e2e/a.e2e.ts", Name: "1. T", Text: text}},
			Contexts: map[string]string{"a.e2e.ts.1. T": "- region \"Session failure\""},
			Refs:     map[string]FailureRef{"a.e2e.ts.1. T": {Context: "x/error-context.md"}},
		}
	}
	plain := failure("Error: expect(received).toEqual(expected)\n\nExpected: 1\nReceived: [\n" + strings.Repeat("  item,\n", 12) + "]")
	got := runReport(plain, 1)
	if strings.Count(got, "item,") != 12 || strings.Contains(got, "lines cut") {
		t.Errorf("want the whole Received block and no cut notice:\n%s", got)
	}
	if strings.Contains(got, "snapshot for") || !strings.Contains(got, "  error-context: x/error-context.md\n") {
		t.Errorf("a non-locator failure must print the path and no snapshot:\n%s", got)
	}
	if got := runReport(failure("Error: x\nLocator: getByText('x')"), 1); !strings.Contains(got, "snapshot for 1. T:") {
		t.Errorf("a locator timeout must print the snapshot:\n%s", got)
	}
	if got := runReport(plain, 1, "--snapshot"); !strings.Contains(got, "snapshot for 1. T:") {
		t.Errorf("--snapshot must print the snapshot:\n%s", got)
	}
}

func TestReport_PlaywrightFallsBackToTheMainBlockWhenNoSnapshotLineMatches(t *testing.T) {
	t.Parallel()
	var main []string
	for i := 1; i <= maxUnitLines+2; i++ {
		main = append(main, fmt.Sprintf("  - text: row%02d", i))
	}
	page := "- banner:\n  - text: top\n- main [ref=e2]:\n" + strings.Join(main, "\n") +
		"\n- contentinfo:\n  - alert: Saving stopped"
	// The quoted term appears in the error details, not on the page.
	md := "# Error details\n\n```\nLocator: getByText('absent')\n```\n\n```yaml\n" + page + "\n```\n"
	wantMain := "  snapshot for 1. T:\n    - main [ref=e2]:\n      - text: row01\n"
	for _, locator := range []string{"getByText(/row/)", "getByText('absent')"} {
		u := Unit{Location: "a.e2e.ts", Name: "1. T", Text: "Error: boom\nLocator: " + locator}
		got := runReport(Outcome{Failures: []Unit{u}, Contexts: map[string]string{"a.e2e.ts.1. T": md}}, 1)
		last := fmt.Sprintf("      - text: row%02d\n", maxUnitLines-1)
		if !strings.Contains(got, wantMain) || !strings.Contains(got, last+"      - alert: Saving stopped\n") {
			t.Errorf("%s: want the first lines of main, then the cause line:\n%s", locator, got)
		}
	}
	u := Unit{Location: "a.e2e.ts", Name: "1. T", Text: "Error: boom"}
	short := "- main:\n  - text: only\n- contentinfo:\n  - text: outside"
	got := runReport(Outcome{Failures: []Unit{u}, Contexts: map[string]string{"a.e2e.ts.1. T": short}}, 1, "--snapshot")
	if !strings.Contains(got, "    - main:\n      - text: only\n") || strings.Contains(got, "outside") {
		t.Errorf("the excerpt must end with the main block:\n%s", got)
	}
	noMain := "```yaml\n- banner:\n" + strings.Join(main, "\n") + "\n```"
	got = runReport(Outcome{Failures: []Unit{u}, Contexts: map[string]string{"a.e2e.ts.1. T": noMain}}, 1, "--snapshot")
	if !strings.Contains(got, "  snapshot for 1. T:\n    - banner:\n") || strings.Count(got, "text: row") != maxUnitLines-1 {
		t.Errorf("without main, want the first lines of the snapshot:\n%s", got)
	}
}

func TestReport_PlaywrightPrintsErrorContextPathAndLine(t *testing.T) {
	u := Unit{Location: "e2e/a.e2e.ts", Name: "1. T", Text: "Error: boom"}
	o := Outcome{Failures: []Unit{u}, Refs: map[string]FailureRef{
		"a.e2e.ts.1. T": {Line: "a.e2e.ts:12", Context: "test-results/x/error-context.md"},
	}}
	got := runReport(o, 1)
	for _, want := range []string{"  at: a.e2e.ts:12\n", "  error-context: test-results/x/error-context.md\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, got)
		}
	}
	o.Refs = nil
	if got := runReport(o, 1); strings.Contains(got, "error-context:") {
		t.Errorf("no refs must print no error-context line:\n%s", got)
	}
}

func TestPlaywrightReadRefs_ListsLineAndAttachment(t *testing.T) {
	dir := t.TempDir()
	report := `{"suites":[{"title":"a.e2e.ts","file":"a.e2e.ts","specs":[
	  {"title":"1. T","file":"a.e2e.ts","line":12,"tests":[{"results":[{"duration":1,"attachments":[{"name":"error-context","path":"/x/error-context.md"}]}]}]}]}]}`
	path := filepath.Join(dir, "report.json")
	if err := os.WriteFile(path, []byte(report), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Playwright{}.ReadRefs(path)
	want := map[string]FailureRef{"a.e2e.ts.1. T": {Line: "a.e2e.ts:12", Context: "/x/error-context.md", Paths: []string{"/x/error-context.md"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("refs = %v, want %v", got, want)
	}
}

func TestReport_PlaywrightPrintsSnapshotsOnlyUnderUnitsShownWithText(t *testing.T) {
	n := maxFullUnits + 3
	o := Outcome{Contexts: map[string]string{}}
	for i := 1; i <= n; i++ {
		name := fmt.Sprintf("%d. T", i)
		text := fmt.Sprintf("Error: boom %d\nLocator: getByText('L%d')", i, i)
		o.Failures = append(o.Failures, Unit{Location: "e2e/a.e2e.ts", Name: name, Text: text})
		o.Contexts["a.e2e.ts."+name] = fmt.Sprintf("- text \"L%d\"", i)
	}
	got := runReport(o, 1)
	if c := strings.Count(got, "snapshot for"); c != maxFullUnits {
		t.Errorf("snapshot blocks = %d, want %d:\n%s", c, maxFullUnits, got)
	}
	for i := 1; i <= maxFullUnits; i++ {
		want := fmt.Sprintf("    Locator: getByText('L%d')\n  snapshot for %d. T:\n    - text \"L%d\"\n", i, i, i)
		if !strings.Contains(got, want) {
			t.Errorf("snapshot %d not directly under its unit:\n%s", i, got)
		}
	}
}

func TestPlaywrightParse_RuleSuffixedListNamesDoNotDoubleTheFailures(t *testing.T) {
	t.Parallel()
	rule := strings.Repeat("─", 30)
	titles := []struct{ file, title string }{
		{"epics", "2. Epic looks right"},
		{"menu", "117. Limits block › a statusline report reaches the open menu"},
		{"menu", "180. Menu limit burn › narrow menu fits; live updates"},
		{"phone", "41. Phone, New Design sheet"},
		{"phone", "24. Phone, Design page"},
	}
	var out, list strings.Builder
	for i, tt := range titles {
		fmt.Fprintf(&out, "  %d) [chromium] › e2e/%s.e2e.ts:20:1 › %s %s\n\n    Error: boom\n\n", i+1, tt.file, tt.title, rule)
		fmt.Fprintf(&list, "    [chromium] › e2e/%s.e2e.ts:20:1 › %s %s\n", tt.file, tt.title, rule)
	}
	out.WriteString("  5 failed\n")
	out.WriteString(list.String())
	out.WriteString("  10 passed\n")
	got := Playwright{}.Parse([]byte(out.String()), 1)
	if len(got.Failures) != 5 || len(got.Tests) != 5 {
		t.Fatalf("failures = %d, tests = %d, want 5: %v", len(got.Failures), len(got.Tests), got.Tests)
	}
	for _, n := range got.Tests {
		n = StableName("playwright", "", n)
		if strings.Contains(n, "─") || strings.HasPrefix(n, "e2e/") {
			t.Errorf("name %q keeps the rule or the e2e/ prefix", n)
		}
	}
}

func TestPlaywrightParse_AHeadingEndingInAStepTitleTakesTheListedName(t *testing.T) {
	t.Parallel()
	// Two generated tests share line 9, and a describe name holds " › ".
	block := func(n int, at, name string) string {
		return fmt.Sprintf("  %d) [chromium] › e2e/%s › %s ───\n\n    Error: boom\n\n    Expected: 1\n    Received: 2\n\n", n, at, name)
	}
	out := block(1, "a.e2e.ts:271:1", "2. Epic › PWA: offline › cold open") +
		block(2, "a.e2e.ts:271:1", "2. Epic › PWA: offline › cold open") +
		block(3, "a.e2e.ts:9:3", "Menu › wide › opens") +
		block(4, "a.e2e.ts:9:3", "Menu › narrow") +
		block(5, "a.e2e.ts:30:1", "7. Flaky › retry me") +
		"  3 failed\n" +
		"    [chromium] › e2e/a.e2e.ts:271:1 › 2. Epic ───\n" +
		"    [chromium] › e2e/a.e2e.ts:9:3 › Menu › wide ───\n" +
		"    [chromium] › e2e/a.e2e.ts:9:3 › Menu › narrow ───\n" +
		"  1 flaky\n" +
		"    [chromium] › e2e/a.e2e.ts:30:1 › 7. Flaky ───\n"
	got := Playwright{}.Parse([]byte(out), 1)

	var names []string
	for _, u := range got.Failures {
		names = append(names, u.Name)
	}
	want := []string{"2. Epic", "2. Epic", "Menu › wide", "Menu › narrow", "7. Flaky"}
	if !slices.Equal(names, want) {
		t.Fatalf("names = %q, want %q", names, want)
	}
	got.Contexts = map[string]string{"a.e2e.ts.2. Epic": "- alert: Saving stopped"}
	got.Refs = map[string]FailureRef{"a.e2e.ts.2. Epic": {Context: "x/error-context.md"}}
	report := runReport(got, 1)
	for _, w := range []string{
		"  2. Epic (x2)\n    in step: PWA: offline › cold open\n    Expected: 1\n    Received: 2\n",
		"  error-context: x/error-context.md\n",
		"  Menu › wide\n    in step: opens\n",
		"  Menu › narrow\n    Expected: 1\n",
	} {
		if !strings.Contains(report, w) {
			t.Errorf("report lacks %q:\n%s", w, report)
		}
	}
}

func TestPlaywrightParse_ARunWithNoListKeepsTheHeadingName(t *testing.T) {
	t.Parallel()
	out := "  1) [chromium] › a.e2e.ts:1:1 › 1. T › a step ───\n\n    Error: boom\n\n  1 passed\n"
	got := Playwright{}.Parse([]byte(out), 1)
	if len(got.Failures) != 1 || got.Failures[0].Name != "1. T › a step" || got.Failures[0].Text != "Error: boom" {
		t.Errorf("failures = %+v, want the heading name and its text", got.Failures)
	}
}

func TestPlaywrightParse_FailureHeadingWithoutRule(t *testing.T) {
	out := "  1) [chromium] › e2e/a.e2e.ts:177:1 › 158. A very long title that fills the line \n\n    Error: boom\n\n  1 failed\n    [chromium] › e2e/a.e2e.ts:177:1 › 158. A very long title that fills the line\n"
	got := Playwright{}.Parse([]byte(out), 1)
	if len(got.Failures) != 1 || got.Failures[0].Text != "Error: boom" {
		t.Errorf("failures = %+v, want one with its error text", got.Failures)
	}
}

func TestPlaywrightReadContexts_ReadsTheAttachedErrorContext(t *testing.T) {
	dir := t.TempDir()
	ctx := filepath.Join(dir, "error-context.md")
	if err := os.WriteFile(ctx, []byte("- region \"X\""), 0o644); err != nil {
		t.Fatal(err)
	}
	report := fmt.Sprintf(`{"suites":[{"title":"a.e2e.ts","file":"a.e2e.ts","specs":[
	  {"title":"1. T","file":"a.e2e.ts","tests":[{"results":[{"duration":1,"attachments":[{"name":"error-context","path":%q}]}]}]},
	  {"title":"2. U","file":"a.e2e.ts","tests":[{"results":[{"duration":1,"attachments":[{"name":"error-context","path":%q}]}]}]}]}]}`,
		ctx, filepath.Join(dir, "missing.md"))
	path := filepath.Join(dir, "report.json")
	if err := os.WriteFile(path, []byte(report), 0o644); err != nil {
		t.Fatal(err)
	}
	byName, byPath := Playwright{}.ReadContexts(path)
	if want := map[string]string{"a.e2e.ts.1. T": "- region \"X\""}; !maps.Equal(byName, want) {
		t.Errorf("by name = %v, want %v", byName, want)
	}
	if want := map[string]string{ctx: "- region \"X\""}; !maps.Equal(byPath, want) {
		t.Errorf("by path = %v, want %v", byPath, want)
	}
}

func TestPlaywrightPlan_RefusesADirWithoutTheConfig(t *testing.T) {
	dir := playwrightDir(t, false)
	_, err := Playwright{}.Plan(nil, dir, nil)
	if err == nil || !strings.Contains(err.Error(), "-C webui") {
		t.Errorf("err = %v, want advice to use -C webui", err)
	}
}

func TestPlaywrightPlan_FromTheRepoRootUsesWebui(t *testing.T) {
	web := playwrightDir(t, true)
	root := filepath.Dir(web)
	os.MkdirAll(filepath.Join(web, "dist"), 0o755)
	os.WriteFile(filepath.Join(web, "dist", "index.html"), nil, 0o644)
	buildWeb = func([]string, string, <-chan struct{}) error {
		t.Fatal("built although webui/dist/index.html exists")
		return nil
	}

	inv, err := Playwright{}.Plan(nil, root, []string{"epics.e2e.ts"})
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(web, "node_modules", ".bin", "playwright"); inv.Bin != want {
		t.Errorf("bin = %q, want %q", inv.Bin, want)
	}
	if want := []string{"test", "--reporter=line,json", "-c", playwrightConfig, "epics.e2e.ts"}; !slices.Equal(inv.Argv, want) {
		t.Errorf("argv = %v, want %v", inv.Argv, want)
	}
	if inv.Dir != web {
		t.Errorf("dir = %q, want %q", inv.Dir, web)
	}
}
