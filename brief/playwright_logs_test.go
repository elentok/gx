package brief

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestPlaywright_ReportStdoutBecomesLogs(t *testing.T) {
	t.Parallel()
	report := `{"suites":[{"title":"a.e2e.ts","file":"a.e2e.ts","specs":[
	  {"title":"1. Quiet","file":"a.e2e.ts","tests":[{"results":[{"stdout":[],"stderr":[]}]}]},
	  {"title":"2. Loud","file":"a.e2e.ts","tests":[{"results":[
	    {"stdout":[{"text":"\u001b[31mDBG one\u001b[0m\n"}],"stderr":[{"text":"oops\n"}]}]}]},
	  {"title":"2. Loud","file":"a.e2e.ts","tests":[{"results":[{"stderr":[{"text":"oops\n"}]}]}]}]}]}`
	path := filepath.Join(t.TempDir(), "report.json")
	if err := os.WriteFile(path, []byte(report), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Playwright{}.ReadLogs(path)
	want := []Unit{{Location: "a.e2e.ts", Name: "2. Loud", Text: "DBG one\noops (x2)"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("logs = %+v, want %+v", got, want)
	}
}

func TestRun_PlaywrightVerbosePrintsConsoleOutput(t *testing.T) {
	dir := playwrightDir(t, true)
	if err := os.MkdirAll(filepath.Join(dir, "dist"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "dist", "index.html"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	// Like Playwright, the fake refuses -v.
	script := `#!/bin/sh
case " $* " in *" -v "*) echo "error: unknown option '-v'"; exit 1;; esac
printf '%s' '{"suites":[{"file":"a.e2e.ts","specs":[{"title":"1. Loud","file":"a.e2e.ts","tests":[{"results":[{"stdout":[{"text":"DBG one\n"}]}]}]}]}]}' > "$PLAYWRIGHT_JSON_OUTPUT_NAME"
echo '  1 passed (1s)'
`
	if err := os.WriteFile(filepath.Join(dir, "node_modules", ".bin", "playwright"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{[]string{"-v", "a.e2e.ts"}, true},
		{[]string{"a.e2e.ts"}, false},
	} {
		var out bytes.Buffer
		if code := Run(Playwright{}, Options{Dir: dir, DataDir: t.TempDir(), Args: tc.args, Out: &out}); code != ExitPass {
			t.Fatalf("%v: exit = %d\n%s", tc.args, code, out.String())
		}
		if got := strings.Contains(out.String(), "a.e2e.ts.1. Loud\n  DBG one\n"); got != tc.want {
			t.Errorf("%v: console output shown = %v, want %v\n%s", tc.args, got, tc.want, out.String())
		}
	}
}
