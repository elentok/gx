package check

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/testutil"
)

func TestLoadSetupResolution(t *testing.T) {
	project := func() (json.RawMessage, error) { return json.RawMessage(`{"setup":["project"]}`), nil }
	const main, legacy = `{"checks":{"setup":["main"]},"size-limits":{"x":1}}`, `{"setup":["legacy"]}`
	cases := []struct {
		name, main, legacy string
		want, wantErr      string
	}{
		{name: "main file", main: main, want: "main"},
		{name: "legacy file", legacy: legacy, want: "legacy"},
		{name: "project settings", want: "project"},
		{name: "main without checks, legacy", main: `{"$schema":"s"}`, legacy: legacy, want: "legacy"},
		{name: "main without checks, project", main: `{"size-limits":{}}`, want: "project"},
		{name: "both", main: main, legacy: legacy, wantErr: ".gx/config.json has checks and .gx/checks.json also exists"},
		{name: "unknown top key", main: `{"lint":"l"}`, want: "project"},
		{name: "unknown checks field", main: `{"checks":{"setup":["main"],"test":{"full":"t","newer":1}}}`, want: "main"},
		{name: "bad checks", main: `{"checks":{"setup":"x"}}`, wantErr: ".gx/config.json: checks: "},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if tc.main != "" {
				testutil.WriteFile(t, root, MainConfigPath, tc.main)
			}
			if tc.legacy != "" {
				testutil.WriteFile(t, root, LegacyChecksPath, tc.legacy)
			}
			got, err := LoadSetup(root, project)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) || strings.Contains(err.Error(), "\n") {
					t.Fatalf("err = %v, want one line with %q", err, tc.wantErr)
				}
				return
			}
			if err != nil || !slices.Equal(got, []string{tc.want}) {
				t.Errorf("setup = %v, %v, want %s", got, err, tc.want)
			}
		})
	}
}

func TestLoadParsedWarnsWhereTheKeyIs(t *testing.T) {
	root := t.TempDir()
	testutil.WriteFile(t, root, MainConfigPath, `{"extra":1,"checks":{"test":{"full":"t","newer":1}}}`)
	_, extra, err := loadParsed(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{`.gx/config.json: unknown key "extra"`, `.gx/config.json: checks: test: unknown field "newer"`}
	if len(extra.warnings) != len(want) {
		t.Fatalf("warnings = %q, want %q", extra.warnings, want)
	}
	for i, w := range want {
		if !strings.HasPrefix(extra.warnings[i], w) {
			t.Errorf("warning %d = %q, want it to start with %q", i, extra.warnings[i], w)
		}
	}
	if out := (Result{Warnings: extra.warnings}).Render(); !strings.Contains(out, "warning: ignored config key: "+extra.warnings[1]+"\n") {
		t.Errorf("render = %q, want the warning line", out)
	}
}

func TestDefaultLineAtNamesTheFileInForce(t *testing.T) {
	for path, want := range map[string]string{"": MainConfigPath, MainConfigPath: MainConfigPath, LegacyChecksPath: LegacyChecksPath} {
		if got := DefaultLineAt("guards", path); got != "none (set a command in "+want+")" {
			t.Errorf("DefaultLineAt(guards, %q) = %q", path, got)
		}
	}
}

func TestMainFileWithChecks(t *testing.T) {
	prev := []byte(`{"size-limits":{"a":1},"checks":{"lint":"old"}}`)
	body, changed, err := MainFileWithChecks(prev, json.RawMessage(`{"lint":"a && b"}`))
	if err != nil || !changed {
		t.Fatalf("changed = %v, err = %v", changed, err)
	}
	want := "{\n  \"checks\": {\n    \"lint\": \"a && b\"\n  },\n  \"size-limits\": {\n    \"a\": 1\n  }\n}\n"
	if string(body) != want {
		t.Errorf("body = %q, want %q", body, want)
	}
	if _, changed, err := MainFileWithChecks(body, json.RawMessage(`{"lint":"a && b"}`)); err != nil || changed {
		t.Errorf("same checks: changed = %v, err = %v", changed, err)
	}
}

func TestEffectiveAffectedVerify(t *testing.T) {
	str := func(s string) *string { return &s }
	cases := []struct {
		name, main string
		project    *string
		noRepo     bool
		want, err  string
	}{
		{name: "unset everywhere", want: "full"},
		{name: "check config alone", main: `{"affected-verify":"affected"}`, want: "affected"},
		{name: "project wins", main: `{"affected-verify":"affected"}`, project: str("full"), want: "full"},
		{name: "no repo file", noRepo: true, project: str("affected"), want: "affected"},
		{name: "bad check config", main: `{"affected-verify":"some"}`, err: "affected-verify"},
		{name: "bad project", project: str("some"), err: "affected-verify"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			if c.main != "" {
				if err := os.MkdirAll(filepath.Join(root, ".gx"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, MainConfigPath), []byte(c.main), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if c.noRepo {
				root = ""
			}
			got, err := EffectiveAffectedVerify(root, config.ProjectFile{AffectedVerify: c.project})
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("err = %v, want %q", err, c.err)
				}
				return
			}
			if err != nil || got != c.want {
				t.Errorf("got %q, %v; want %q", got, err, c.want)
			}
		})
	}
}

func TestMainFileWithChecksKeepsAffectedVerify(t *testing.T) {
	body, _, err := MainFileWithChecks([]byte(`{"affected-verify":"affected"}`), json.RawMessage(`{"lint":"a"}`))
	if err != nil || !strings.Contains(string(body), `"affected-verify": "affected"`) {
		t.Errorf("body = %q, err = %v", body, err)
	}
}
