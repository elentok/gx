package brief

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRawHead_StartsAtTheErrorAndDropsBuildNoise(t *testing.T) {
	out := "dist/assets/a.woff2  12 kB\n(!) Some chunks are larger than 500 kB\n- Use dynamic import()\n\n" +
		"\x1b[31mError: expect(locator).toBeVisible() failed\x1b[0m\nline 2\n"
	var w bytes.Buffer
	rawHead(&w, []byte(out), "")
	want := "Error: expect(locator).toBeVisible() failed\nline 2\n"
	if w.String() != want {
		t.Errorf("rawHead = %q, want %q", w.String(), want)
	}
}

func TestRenderUnits_CollapsesIdenticalUnitsWithACount(t *testing.T) {
	u := Unit{Location: "pkg", Name: "TestA", Text: "a_test.go:7: boom"}
	var w bytes.Buffer
	renderUnits(&w, []Unit{u, u, u})
	want := "pkg\n  TestA (x3) a_test.go:7\n    a_test.go:7: boom\n"
	if w.String() != want {
		t.Errorf("renderUnits = %q, want %q", w.String(), want)
	}
}

func TestRenderUnits_ManyBuildFailuresEachShowFileLine(t *testing.T) {
	var units []Unit
	for i := range maxFullUnits + 3 {
		pkg := "example.com/p" + string(rune('a'+i))
		units = append(units, Unit{Location: pkg, Name: pkg, Kind: KindBuildFailed, Text: "./x.go:" + string(rune('1'+i)) + ":5: undefined: foo"})
	}
	var w bytes.Buffer
	renderUnits(&w, units)
	for i := range units {
		if want := "x.go:" + string(rune('1'+i)); !strings.Contains(w.String(), want) {
			t.Errorf("no %q for unit %d in:\n%s", want, i, w.String())
		}
	}
}

func TestGoTestParse_CountRunsKeepOneRunsText(t *testing.T) {
	var out strings.Builder
	for range 2 {
		out.WriteString(`{"Action":"run","Package":"p","Test":"TestA"}` + "\n")
		out.WriteString(`{"Action":"output","Package":"p","Test":"TestA","Output":"a_test.go:1: boom\n"}` + "\n")
		out.WriteString(`{"Action":"fail","Package":"p","Test":"TestA"}` + "\n")
	}
	got := GoTest{}.Parse([]byte(out.String()), 1)
	var w bytes.Buffer
	renderUnits(&w, got.Failures)
	if want := "p\n  TestA (x2) a_test.go:1\n    a_test.go:1: boom\n"; w.String() != want {
		t.Errorf("renderUnits = %q, want %q", w.String(), want)
	}
}

func TestGoTestParse_CountRunsKeepTheFirstFailingRun(t *testing.T) {
	run := func(test, result string, output ...string) string {
		return goResult("run", test) + strings.Join(output, "") + goResult(result, test)
	}
	line := func(test, text string) string { return goOutput(t, test, "    a_test.go:"+text) }
	for name, tc := range map[string]struct{ out, want string }{
		"fail then pass": {
			run("TestA", "fail", line("TestA", "1: boom")) + run("TestA", "pass", line("TestA", "2: fine")),
			"p\n  TestA a_test.go:1\n        a_test.go:1: boom\n",
		},
		"error-led failure then pass": {
			run("TestA", "fail", line("TestA", "1: starting"), goErrorOutput(t, "TestA", "error", "    a_test.go:2: boom")) +
				run("TestA", "pass", line("TestA", "3: fine")),
			"p\n  TestA a_test.go:2\n        a_test.go:2: boom\n        a_test.go:1: starting\n",
		},
		"two messages": {
			run("TestA", "fail", line("TestA", "1: first")) + run("TestA", "fail", line("TestA", "2: second")),
			"p\n  TestA (x2) a_test.go:1\n        a_test.go:1: first\n",
		},
		"subtest": {
			goResult("run", "TestA") + run("TestA/x", "fail", line("TestA/x", "1: boom")) + goResult("fail", "TestA") +
				goResult("run", "TestA") + run("TestA/x", "pass", line("TestA/x", "2: fine")) + goResult("pass", "TestA"),
			"p\n  TestA/x a_test.go:1\n        a_test.go:1: boom\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			var w bytes.Buffer
			renderUnits(&w, GoTest{}.Parse([]byte(tc.out), 1).Failures)
			if w.String() != tc.want {
				t.Errorf("renderUnits = %q, want %q", w.String(), tc.want)
			}
		})
	}
}

func TestRawHead_FallsBackToTheTail(t *testing.T) {
	var lines []string
	for i := range 30 {
		lines = append(lines, "line "+string(rune('a'+i%26)))
	}
	lines[29] = "the last line"
	var w bytes.Buffer
	rawHead(&w, []byte(strings.Join(lines, "\n")+"\n"), "")
	if !strings.Contains(w.String(), "the last line") || strings.Contains(w.String(), "cut") {
		t.Errorf("tail fallback lost the last line or cut it:\n%s", w.String())
	}
}

func TestRenderUnits_GoFailureDropsJSONLogLinesAndShowsAssertionFirst(t *testing.T) {
	var text strings.Builder
	for i := range 10 {
		fmt.Fprintf(&text, "{\"level\":\"info\",\"msg\":\"request %d\"}\n", i)
	}
	text.WriteString("a_test.go:42: got 1, want 2\nctx 1\nctx 2\nctx 3\nctx 4")
	var w bytes.Buffer
	renderUnits(&w, []Unit{{Location: "pkg", Name: "TestA", Text: text.String()}})
	want := "pkg\n  TestA a_test.go:42\n    a_test.go:42: got 1, want 2\n    ctx 1\n    ctx 2\n    ctx 3\n    ctx 4\n"
	if w.String() != want {
		t.Errorf("renderUnits = %q, want %q", w.String(), want)
	}
}

func TestRenderUnits_CutNoticesNameTheLogPath(t *testing.T) {
	text := "a_test.go:42: got 1, want 2\nc1\nc2\nc3\nc4\n" + strings.Repeat("x", maxLineChars+5)
	var w bytes.Buffer
	renderUnitsWith(&w, []Unit{{Location: "pkg", Name: "TestA", Text: text}}, maxFullUnits, func(Unit) string { return "/logs/a.log" }, nil)
	if want := "[2 more lines cut, search the log: /logs/a.log]"; !strings.Contains(w.String(), want) {
		t.Errorf("line cut notice lacks the log path:\n%s", w.String())
	}
	w.Reset()
	rawHead(&w, []byte("error: first\n"+strings.Repeat("y", maxLineChars+500)), "/logs/b.log")
	if want := "[500 more chars cut, search the log: /logs/b.log]"; !strings.Contains(w.String(), want) {
		t.Errorf("char cut notice lacks the log path:\n%s", w.String())
	}
}

func TestRenderUnits_HugeGoFirstLineIsCutInTheMiddle(t *testing.T) {
	t.Parallel()
	hint := func(Unit) string { return "/logs/a.log" }
	huge := "a_test.go:1: " + strings.Repeat("h", 600) + strings.Repeat("t", 400)
	wantCut := huge[:500] + "[213 more chars cut, search the log: /logs/a.log]" + huge[len(huge)-300:]
	for name, led := range map[string]bool{"plain": false, "error led": true} {
		var w bytes.Buffer
		renderUnitsWith(&w, []Unit{{Location: "pkg", Name: "TestA", Text: huge, ErrorLed: led}}, maxFullUnits, hint, nil)
		if !strings.Contains(w.String(), "    "+wantCut+"\n") {
			t.Errorf("%s: huge line not cut in the middle:\n%s", name, w.String())
		}
		w.Reset()
		short := "a_test.go:1: " + strings.Repeat("g", 350)
		renderUnitsWith(&w, []Unit{{Location: "pkg", Name: "TestA", Text: short, ErrorLed: led}}, maxFullUnits, hint, nil)
		if !strings.Contains(w.String(), short) || strings.Contains(w.String(), "cut") {
			t.Errorf("%s: short line was cut:\n%s", name, w.String())
		}
	}
}

func TestRenderUnits_RepeatedMessagePrintsOnce(t *testing.T) {
	t.Parallel()
	msg := strings.Repeat("status 404 ", 10)
	render := func(a, b Unit) string {
		var w bytes.Buffer
		renderUnits(&w, []Unit{a, b})
		return w.String()
	}
	got := render(Unit{Location: "pkg", Name: "TestA", Text: "a_test.go:10: " + msg}, Unit{Location: "pkg", Name: "TestB", Text: "b_test.go:99: " + msg})
	if want := "    [same message as pkg.TestA]\n"; !strings.Contains(got, want) || strings.Count(got, "status 404") != 10 {
		t.Errorf("same message not printed once:\n%s", got)
	}
	got = render(Unit{Location: "pkg", Name: "TestA", Text: "a_test.go:10: " + msg}, Unit{Location: "pkg", Name: "TestB", Text: "a_test.go:10: " + msg + "other"})
	if strings.Contains(got, "same message") {
		t.Errorf("different messages grouped:\n%s", got)
	}
	got = render(Unit{Location: "pkg", Name: "TestA", Text: "a_test.go:10: " + msg, Step: "s1"}, Unit{Location: "pkg", Name: "TestB", Text: "a_test.go:10: " + msg, Step: "s2"})
	if strings.Contains(got, "same message") {
		t.Errorf("different steps grouped:\n%s", got)
	}
	got = render(Unit{Location: "pkg", Name: "TestA", Text: "a_test.go:10: bad"}, Unit{Location: "pkg", Name: "TestB", Text: "b_test.go:11: bad"})
	if strings.Contains(got, "same message") || strings.Count(got, "bad") != 2 {
		t.Errorf("short message was replaced:\n%s", got)
	}
}

func TestRenderUnits_JSFirstLineIsCutOnlyWhenHuge(t *testing.T) {
	t.Parallel()
	head := "AssertionError: "
	huge := head + strings.Repeat("g", 2500)
	short := head + strings.Repeat("g", 1900)
	for name, c := range map[string]struct{ text, want string }{
		"huge":       {huge, "    " + huge[:2000] + "[516 more chars cut, search the log: /logs/a.log]\n"},
		"after step": {"in step: a › b\n" + huge, "    " + huge[:2000] + "[516 more chars cut"},
		"short":      {short, "    " + short + "\n"},
	} {
		var w bytes.Buffer
		renderUnitsWith(&w, []Unit{{Location: "a.test.tsx", Name: "t", Text: c.text}}, maxFullUnits, func(Unit) string { return "/logs/a.log" }, nil)
		if !strings.Contains(w.String(), c.want) {
			t.Errorf("%s:\n%s", name, w.String())
		}
	}
}

func TestRenderUnits_ShortDOMDumpPrintsItsLinesNotANotice(t *testing.T) {
	t.Parallel()
	render := func(dump string) string {
		var w bytes.Buffer
		renderUnitsWith(&w, []Unit{{Location: "a.test.tsx", Name: "t", Text: "Unable to find role\n" + dump}}, maxFullUnits, func(Unit) string { return "/logs/a.log" }, nil)
		return w.String()
	}
	if got := render("<body>\n</body>"); !strings.Contains(got, "    <body>\n    </body>\n") || strings.Contains(got, "DOM dump") {
		t.Errorf("short dump was hidden:\n%s", got)
	}
	long := "<body>\n" + strings.Repeat("  <div>some markup</div>\n", 20) + "</body>"
	if got := render(long); !strings.Contains(got, "more DOM dump lines cut") || strings.Contains(got, "some markup") {
		t.Errorf("long dump was shown:\n%s", got)
	}
}

func TestRenderUnits_VitestFailureDropsActWarnings(t *testing.T) {
	text := "Warning: An update to Foo inside a test was not wrapped in act(...).\n\n" +
		"When testing, code that causes React state updates should be wrapped into act(...):\n\n" +
		"act(() => {\n  /* fire events that update state */\n});\n\n" +
		"This ensures that you're testing the behavior. Learn more at https://reactjs.org/link/wrap-tests-with-act\n" +
		"AssertionError: expected 1 to be 2\nExpected: 2\nReceived: 1"
	var w bytes.Buffer
	renderUnits(&w, []Unit{{Location: "a.test.ts", Name: "t", Text: text}})
	want := "a.test.ts\n  t\n    AssertionError: expected 1 to be 2\n    Expected: 2\n    Received: 1\n"
	if w.String() != want {
		t.Errorf("renderUnits = %q, want %q", w.String(), want)
	}
}

func TestRenderUnits_ManyFailuresWithOneCauseShowTheCauseOnce(t *testing.T) {
	var units []Unit
	for i := range 100 {
		units = append(units, Unit{Location: "a.test.ts", Name: fmt.Sprintf("test %d", i), Text: "ReferenceError: foo is not defined"})
	}
	var w bytes.Buffer
	renderUnits(&w, units)
	want := "100 tests failed with the same cause:\n  ReferenceError: foo is not defined\n"
	if w.String() != want {
		t.Errorf("renderUnits = %q, want %q", w.String(), want)
	}
}

// loggedVitest is Vitest whose run prints a saved report.
type loggedVitest struct {
	Vitest
	report string
}

func (v loggedVitest) Plan([]string, string, []string) (Invocation, error) {
	return Invocation{Bin: "sh", Argv: []string{"-c", `cat "$1"; exit 1`, "sh", v.report}}, nil
}

// domReport writes a vitest report of failing tests with colored messages, one
// per entry of messages, each followed by a DOM dump of its own.
func domReport(t *testing.T, messages ...string) string {
	t.Helper()
	var results []map[string]any
	for i, m := range messages {
		dump := "Ignored nodes: comments, script, style\n\x1b[36m<body>\x1b[39m\n"
		for n := range 40 {
			dump += fmt.Sprintf("  \x1b[33m<p%d-%d />\x1b[39m\n", i, n)
		}
		results = append(results, map[string]any{
			"fullName": fmt.Sprintf("test %d", i), "status": "failed",
			"failureMessages": []string{"\x1b[31m" + m + "\x1b[39m\n\n" + dump + "</body>\n    at a.test.ts:1:1"},
		})
	}
	data, err := json.Marshal(map[string]any{
		"numTotalTests": len(messages),
		"testResults":   []map[string]any{{"name": "a.test.ts", "status": "failed", "assertionResults": results}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// encoding/json sorts the keys, and Parse looks for this one first.
	data = append([]byte(`{"numTotalTestSuites":1,`), data[1:]...)
	path := filepath.Join(t.TempDir(), "report.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRun_VitestDOMDumpIsShortAndPrintedOncePerMessage(t *testing.T) {
	var w bytes.Buffer
	tool := loggedVitest{report: domReport(t, "Error: no button", "Error: no button", "Error: no link")}
	Run(tool, Options{Dir: t.TempDir(), DataDir: t.TempDir(), Out: &w})
	got := w.String()
	if strings.Contains(got, "\x1b") {
		t.Errorf("report holds escape codes:\n%q", got)
	}
	for _, want := range []string{
		"test 0\n    Error: no button\n    [43 more DOM dump lines cut, search the log: ",
		"test 1\n    [same message as a.test.ts.test 0]\n  test 2",
		"test 2\n    Error: no link\n    [43 more DOM dump lines cut",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("report lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "<body>") || strings.Contains(got, "<p0-0") {
		t.Errorf("report holds DOM dump lines:\n%s", got)
	}
}

func TestFailures_VitestLogKeepsFullDumpsWithoutEscapes(t *testing.T) {
	data := t.TempDir()
	tool := loggedVitest{report: domReport(t, "Error: no button", "Error: no button")}
	_, outcome := RunOutcome(tool, Options{Dir: t.TempDir(), DataDir: data, Out: &bytes.Buffer{}})
	var w bytes.Buffer
	Failures(data, outcome.LogPath, "", false, &w)
	got := w.String()
	if strings.Contains(got, "\x1b") {
		t.Errorf("failures hold escape codes:\n%q", got)
	}
	for _, want := range []string{"<p0-19 />", "<p1-19 />"} {
		if !strings.Contains(got, want) {
			t.Errorf("failures lack %q:\n%s", want, got)
		}
	}
}

func TestFailures_BaseRunRerunLineOutlivesTheCheckout(t *testing.T) {
	real := t.TempDir()
	checkout := filepath.Join(t.TempDir(), "checkout")
	if err := os.Symlink(real, checkout); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatal(err)
	}
	report := filepath.Join(t.TempDir(), "report.json")
	body := fmt.Sprintf(`{"numTotalTestSuites":1,"numTotalTests":1,"testResults":[{"name":%q,"status":"failed",`+
		`"assertionResults":[{"fullName":"adds","status":"failed","failureMessages":["boom"]}]}]}`,
		filepath.Join(resolved, "a.test.ts"))
	if err := os.WriteFile(report, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	o := Options{Dir: checkout, DataDir: data, Args: []string{"related", "a.ts"}, BaseRef: "main", Out: io.Discard}
	_, outcome := RunOutcome(loggedVitest{report: report}, o)
	if err := os.RemoveAll(real); err != nil {
		t.Fatal(err)
	}

	var w bytes.Buffer
	Failures(data, outcome.LogPath, "adds", false, &w)
	want := "re-run only the failing tests: gx brief vitest --base main a.test.ts -t '^(adds)$'\n"
	if !strings.Contains(w.String(), want) {
		t.Errorf("want %q in:\n%s", want, w.String())
	}
}

func TestFailures_CheckLogRerunLineNamesTheToolOfTheFailure(t *testing.T) {
	log := "== go ==\nFAIL go-test: 1 failed in 1s\nexample.com/a\n  TestA\n        a_test.go:1: x\n" +
		"== e2e ==\nFAIL playwright: 1 failed in 1s\ne2e/codex.e2e.ts\n  117. Default harness\n    Expected: 1\n" +
		"== web ==\nFAIL vitest: 1 failed in 1s\nsrc/a.test.ts\n  adds\n    boom\n"
	units := ParseCheckLog([]byte(log))
	var tools []string
	for _, u := range units {
		tools = append(tools, u.Tool)
	}
	if want := []string{"go-test", "playwright", "vitest"}; !slices.Equal(tools, want) {
		t.Fatalf("tools = %v, want %v", tools, want)
	}
	path := filepath.Join(t.TempDir(), "test.log")
	if err := os.WriteFile(path, []byte(log), 0o644); err != nil {
		t.Fatal(err)
	}
	for test, want := range map[string]string{
		"117. Default harness": "gx brief -C webui playwright e2e/codex.e2e.ts",
		"adds":                 "gx brief -C webui vitest",
		"TestA":                "gx brief go-test example.com/a -run",
	} {
		var w bytes.Buffer
		Failures(t.TempDir(), path, test, false, &w)
		if !strings.Contains(w.String(), want) || strings.Count(w.String(), "re-run only") != 1 {
			t.Errorf("%s: want one rerun line with %q in:\n%s", test, want, w.String())
		}
	}
}

func TestParseCheckLog_VitestUnhandledErrors(t *testing.T) {
	log := "== test ==\nFAIL vitest: tests passed, 1 unhandled error in 3.2s\n" +
		"TypeError: sheet.replaceSync is not a function\n ❯ src/sheet.ts:12:3\n/data/brief/1-vitest.log\n"

	units := ParseCheckLog([]byte(log))

	want := []Unit{{
		Name:    "vitest unhandled errors",
		Text:    "1 unhandled error\nTypeError: sheet.replaceSync is not a function\n❯ src/sheet.ts:12:3",
		Kind:    KindTest,
		Tool:    "vitest",
		LogPath: "/data/brief/1-vitest.log",
	}}
	if !slices.Equal(units, want) {
		t.Fatalf("units = %+v, want %+v", units, want)
	}
	if got := units[0].String(); got != "vitest unhandled errors" {
		t.Errorf("name = %q", got)
	}
	if got := (Vitest{}).RerunArgs(nil, units); got != nil {
		t.Errorf("rerun args = %q, want none: no test carries the errors", got)
	}
}

func vitestUnits(n int) []Unit {
	var units []Unit
	for i := range n {
		units = append(units, Unit{Location: "a.test.ts", Name: fmt.Sprintf("test number %d", i), Text: "x"})
	}
	return units
}

func TestPrintRerun_CapsToFirstNFailures(t *testing.T) {
	units := vitestUnits(5)
	for i := range units {
		units[i].Name = strings.Repeat("x", 300) + fmt.Sprint(i)
	}
	var w bytes.Buffer
	printRerun(&w, Vitest{}, "", nil, nil, units)
	cmd, note, _ := strings.Cut(w.String(), "\n")
	n := strings.Count(cmd, strings.Repeat("x", 300))
	if len(cmd) > maxRerunChars || n == 0 || n == 5 {
		t.Errorf("command is %d chars, names %d of 5: %.200s", len(cmd), n, cmd)
	}
	if want := fmt.Sprintf("(first %d of 5 failing tests; use `gx brief failures <log> <test>` for the rest)\n", n); note != want {
		t.Errorf("note = %q, want %q", note, want)
	}
	if next := rerunLine("vitest", "", Vitest{}.RerunArgs(nil, units[:n+1])); len(next) <= maxRerunChars {
		t.Errorf("prefix of %d is not the largest that fits", n)
	}
}

func TestPrintRerun_CapsTheFileFormToWholeFiles(t *testing.T) {
	var units []Unit
	for i := range 100 {
		units = append(units, Unit{Location: fmt.Sprintf("src/%s/file%d.test.ts", strings.Repeat("d", 40), i/2), Name: fmt.Sprintf("t%d", i)})
	}
	var w bytes.Buffer
	printRerun(&w, Vitest{}, "", nil, nil, units)
	cmd, note, _ := strings.Cut(w.String(), "\n")
	if len(cmd) > maxRerunChars || strings.Contains(cmd, "-t") || strings.Contains(cmd, "file99.test.ts") {
		t.Errorf("command is %d chars: %.200s", len(cmd), cmd)
	}
	files := strings.Count(cmd, ".test.ts")
	if want := fmt.Sprintf("(first %d of 100 failing tests; use `gx brief failures <log> <test>` for the rest)\n", files*2); note != want {
		t.Errorf("note = %q, want %q", note, want)
	}
}

func TestPrintRerun_UnderCapPrintsFullCommandWithoutNote(t *testing.T) {
	units := vitestUnits(2)
	var w bytes.Buffer
	printRerun(&w, Vitest{}, "", nil, nil, units)
	want := rerunLine("vitest", "", Vitest{}.RerunArgs(nil, units)) + "\n"
	if w.String() != want {
		t.Errorf("printRerun = %q, want %q", w.String(), want)
	}
}

func TestRerunLine_NamesTheWebuiDir(t *testing.T) {
	got := rerunLine("playwright", "webui", []string{"epics.e2e.ts"})
	if want := "re-run only the failing tests: gx brief -C webui playwright epics.e2e.ts"; got != want {
		t.Errorf("rerunLine = %q, want %q", got, want)
	}
}
