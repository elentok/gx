package brief

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestTscParse_KeepsFilelessDiagnosticsAsGlobalUnit(t *testing.T) {
	out := "src/a.ts(1,14): error TS2322: Type 'string' is not assignable to type 'number'.\n" +
		"error TS5101: Option 'baseUrl' is deprecated.\n" +
		"  Specify compilerOption 'ignoreDeprecations'.\n"
	got := Tsc{}.Parse([]byte(out), 2)
	if len(got.Failures) != 2 {
		t.Fatalf("failures = %+v, want a file unit and a global unit", got.Failures)
	}
	g := got.Failures[1]
	if g.Location != "(global)" || g.Name != "1 error" {
		t.Errorf("global unit = %+v, want location (global), name 1 error", g)
	}
	want := "error TS5101: Option 'baseUrl' is deprecated.\n  Specify compilerOption 'ignoreDeprecations'."
	if g.Text != want {
		t.Errorf("global text = %q, want %q", g.Text, want)
	}
}

func TestBiomeParse(t *testing.T) {
	t.Parallel()
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	cases := []struct {
		sample  string
		out     string // overrides sample
		units   int    // failure units, 0 means pass
		text    string
		wantRaw bool
	}{
		{sample: "biome-clean.txt"},
		{sample: "biome-info.txt", units: 1, text: "3:14 lint/style/useTemplate"},
		{sample: "biome-warning.txt", units: 1, text: "1:8 lint/suspicious/noExplicitAny"},
		{sample: "biome-error.txt", units: 1, text: "2:7 lint/correctness/noUnusedVariables"},
		{sample: "biome-hidden.txt", units: 1, text: "4 diagnostics were not printed"},
		{out: "The `json` reporter is experimental.\nsomething else\n", units: 1, text: "something else"},
	}
	for _, c := range cases {
		out := []byte(c.out)
		if c.sample != "" {
			out = read(c.sample)
		}
		got := Biome{}.Parse(out, 0)
		if len(got.Failures) != c.units {
			t.Errorf("%s%q: failures = %+v, want %d", c.sample, c.out, got.Failures, c.units)
			continue
		}
		if c.units == 0 && got.Units == 0 {
			t.Errorf("%s: a pass must count a unit", c.sample)
		}
		if c.units > 0 && !strings.Contains(got.Failures[0].Text, c.text) {
			t.Errorf("%s%q: text = %q, want %q", c.sample, c.out, got.Failures[0].Text, c.text)
		}
	}
	two := Biome{}.Parse(read("biome-info.txt"), 0)
	if two.Failures[0].Location != "src/a.ts" || two.Failures[0].Name != "2 findings" {
		t.Errorf("unit = %+v, want src/a.ts with 2 findings", two.Failures[0])
	}
}

func TestVitestParse_ReportsUnhandledErrorsWhenTestsPass(t *testing.T) {
	out := `{"numTotalTestSuites":1,"numTotalTests":1,"testResults":[{"name":"a.test.ts","status":"passed","assertionResults":[{"fullName":"a","status":"passed"}]}]}
 ⎯⎯⎯⎯⎯⎯ Unhandled Errors ⎯⎯⎯⎯⎯⎯

Vitest caught 7 unhandled errors during the test run.
This might cause false positive tests.

 ⎯⎯⎯⎯⎯⎯ Unhandled Error ⎯⎯⎯⎯⎯⎯⎯
TypeError: shell?.closeSliding is not a function
 ❯ src/palette.ts:12:3
 ❯ src/other.ts:1:1
`
	got := Vitest{}.Parse([]byte(out), 1)
	want := "7 unhandled errors\nTypeError: shell?.closeSliding is not a function\n ❯ src/palette.ts:12:3"
	if got.Unhandled != want {
		t.Errorf("Unhandled = %q, want %q", got.Unhandled, want)
	}
	var b strings.Builder
	report(Vitest{}, Options{Out: &b}, got, []byte(out), indexEntry{Exit: 1, Log: "/log"})
	if s := b.String(); !strings.HasPrefix(s, "FAIL vitest: tests passed, 7 unhandled errors") || strings.Contains(s, "numTotalTests") {
		t.Errorf("report = %q", s)
	}
}

func TestVitestParse_ConsoleOutputBecomesLogs(t *testing.T) {
	t.Parallel()
	out := `{"numTotalTestSuites":1,"numTotalTests":1,"testResults":[{"name":"/w/a.test.ts","status":"passed","assertionResults":[{"fullName":"s loud","status":"passed"}]}]}
gx-brief-console:[{"file":"/w/a.test.ts","name":"s loud","lines":["\u001b[31mDBG one\u001b[0m","oops","oops"]}]
`
	got := Vitest{}.Parse([]byte(out), 0)
	stripANSI(&got)
	want := []Unit{{Location: "/w/a.test.ts", Name: "s loud", Text: "DBG one\noops (x2)"}}
	if !reflect.DeepEqual(got.Logs, want) {
		t.Errorf("logs = %+v, want %+v", got.Logs, want)
	}
}

func TestVitestPlan_VerboseAddsConsoleReporter(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bin := filepath.Join(dir, "node_modules", ".bin")
	// The bin lookup stops at the git root.
	for _, d := range []string{bin, filepath.Join(dir, ".git")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "vitest"), nil, 0o755); err != nil {
		t.Fatal(err)
	}
	argv := func(args ...string) []string {
		p, err := Vitest{}.Plan(nil, dir, args)
		if err != nil {
			t.Fatal(err)
		}
		return p.Argv
	}
	workers := "--maxWorkers=" + strconv.Itoa(VitestMaxWorkers(runtime.NumCPU()))
	quiet := []string{"run", "--reporter=json", workers, "a.test.ts"}
	if got := argv("a.test.ts"); !slices.Equal(got, quiet) {
		t.Errorf("argv = %v, want %v", got, quiet)
	}
	got := argv("-v", "a.test.ts")
	reporter := slices.IndexFunc(got, func(a string) bool {
		return strings.HasPrefix(a, "--reporter=") && strings.HasSuffix(a, ".mjs")
	})
	if reporter < 0 || slices.Contains(got, "-v") {
		t.Fatalf("argv = %v, want a console reporter and no -v", got)
	}
	if rest := slices.Delete(slices.Clone(got), reporter, reporter+1); !slices.Equal(rest, quiet) {
		t.Errorf("argv without the reporter = %v, want %v", rest, quiet)
	}
}

func TestVitestMaxWorkers(t *testing.T) {
	for cores, want := range map[int]int{1: 1, 4: 1, 8: 2, 12: 3, 64: 3} {
		if got := VitestMaxWorkers(cores); got != want {
			t.Errorf("VitestMaxWorkers(%d) = %d, want %d", cores, got, want)
		}
	}
}
