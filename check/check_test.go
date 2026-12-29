package check

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/gocachegate"
	"github.com/elentok/gx/testutil"
)

func TestSchemaNamesExactlyTheKinds(t *testing.T) {
	data, err := os.ReadFile("../docs/checks-schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties           map[string]json.RawMessage `json:"properties"`
		AdditionalProperties *bool                      `json:"additionalProperties"`
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	var got []string
	for k := range schema.Properties {
		got = append(got, k)
	}
	slices.Sort(got)
	want := append([]string{"$schema", SetupKey, LargeFilesKey}, Kinds...)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("schema properties = %v, want %v", got, want)
	}
	if schema.AdditionalProperties == nil || *schema.AdditionalProperties {
		t.Error("schema must set additionalProperties: false")
	}
}

func TestParseConfigSetup(t *testing.T) {
	cfg, err := ParseConfig([]byte(`{"setup":["pnpm install","go mod download"],"lint":"l"}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg[SetupKey]; ok || len(cfg) != 1 {
		t.Errorf("cfg = %+v, want only lint", cfg)
	}
	if _, err := ParseConfig([]byte(`{"setup":[]}`)); err != nil {
		t.Errorf("empty list: err = %v, want nil", err)
	}
	if _, err := ParseConfig([]byte(`{"setup":null}`)); !errors.Is(err, errSetupShape) {
		t.Errorf("null: err = %v, want errSetupShape", err)
	}
	for name, in := range map[string]string{
		"string":  `{"setup":"pnpm install"}`,
		"number":  `{"setup":3}`,
		"empty":   `{"setup":["a",""]}`,
		"nonstr":  `{"setup":[1]}`,
		"objects": `{"setup":[{"command":"a"}]}`,
	} {
		_, err := ParseConfig([]byte(in))
		if err == nil || !strings.Contains(err.Error(), "setup") || strings.Contains(err.Error(), "\n") {
			t.Errorf("%s: err = %v, want a one-line error naming setup", name, err)
		}
	}
}

func TestLoadSetup(t *testing.T) {
	project := func(raw string) func() (json.RawMessage, error) {
		return func() (json.RawMessage, error) { return json.RawMessage(raw), nil }
	}
	cases := []struct {
		name    string
		repo    string // empty: no repo file
		project func() (json.RawMessage, error)
		want    []string
	}{
		{"repo file wins", `{"setup":["a"]}`, project(`{"setup":["b"]}`), []string{"a"}},
		{"repo file without setup does not fall back", `{"lint":"l"}`, project(`{"setup":["b"]}`), nil},
		{"project fallback", "", project(`{"setup":["b","c"]}`), []string{"b", "c"}},
		{"neither", "", project(`{"lint":"l"}`), nil},
		{"no project source", "", nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if tc.repo != "" {
				p := filepath.Join(root, LegacyChecksPath)
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(tc.repo), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			got, err := LoadSetup(root, tc.project)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("setup = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLoadSetupBadShapeNamesFile(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, LegacyChecksPath)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{"setup":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSetup(root, nil); err == nil || !strings.Contains(err.Error(), LegacyChecksPath) {
		t.Errorf("err = %v, want it to name %s", err, LegacyChecksPath)
	}
}

func TestParseConfigAffected(t *testing.T) {
	cfg, err := ParseConfig([]byte(`{"test":{"full":"t","affected":"a {files}"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg["test"].Affected; got != "a {files}" {
		t.Errorf("Affected = %q", got)
	}
	if _, err := ParseConfig([]byte(`{"test":{"full":"t","affected":""}}`)); err == nil || !strings.Contains(err.Error(), `"affected" must not be empty`) {
		t.Errorf("empty affected: err = %v", err)
	}
}

func TestParseConfig(t *testing.T) {
	cfg, err := ParseConfig([]byte(`{"$schema":"x","format":"f {files}","lint":false,"test":{"full":"t"},"typecheck":{"changed":"c","full":"t"}}`))
	if err != nil {
		t.Fatal(err)
	}
	want := Config{
		"format":    {Changed: "f {files}", Full: "f {files}"},
		"lint":      {Off: true},
		"test":      {Full: "t"},
		"typecheck": {Changed: "c", Full: "t"},
	}
	for k, w := range want {
		if !reflect.DeepEqual(cfg[k], w) {
			t.Errorf("%s = %+v, want %+v", k, cfg[k], w)
		}
	}
	cfg, err = ParseConfig([]byte(`{"test":{"full":"t","always":["a","b"]}}`))
	if err != nil || !reflect.DeepEqual(cfg["test"].Always, []AlwaysEntry{{Command: "a"}, {Command: "b"}}) {
		t.Errorf("always = %+v, err %v", cfg["test"].Always, err)
	}
	cfg, err = ParseConfig([]byte(`{"test":{"full":"t","always":["a",{"command":"b","files":["**/*.go"]}]}}`))
	if err != nil || len(cfg["test"].Always) != 2 || cfg["test"].Always[1].Command != "b" || cfg["test"].Always[1].Files[0] != "**/*.go" {
		t.Errorf("object always = %+v, err %v", cfg["test"].Always, err)
	}
	for _, bad := range []string{
		`{"test":{"full":"t","always":"a"}}`, `{"test":{"full":"t","always":[1]}}`, `{"test":{"full":"t","always":[""]}}`,
		`{"test":{"full":"t","always":[{"files":["a"]}]}}`, `{"test":{"full":"t","always":[{"command":"","files":["a"]}]}}`,
		`{"test":{"full":"t","always":[{"command":"a"}]}}`, `{"test":{"full":"t","always":[{"command":"a","files":[]}]}}`,
		`{"test":{"full":"t","always":[{"command":"a","files":[""]}]}}`,
	} {
		if _, err := ParseConfig([]byte(bad)); err == nil {
			t.Errorf("%s: want an error", bad)
		}
	}
	if _, err := ParseConfig([]byte(`{}`)); err != nil {
		t.Errorf("{} must be valid: %v", err)
	}
	for _, bad := range []string{`nope`, `{"lint":true}`, `{"lint":1}`, `{"lint":{"changed":"x"}}`, `{"lint":""}`} {
		if _, err := ParseConfig([]byte(bad)); err == nil {
			t.Errorf("%s: want an error", bad)
		}
	}
}

func TestParseConfigUnknownFieldNamesRebuild(t *testing.T) {
	for _, bad := range []string{
		`{"test":{"full":"t","always":"x"}}`, `{"test":{"full":"t","always":[1]}}`,
		`{"setup":"x"}`, `{"setup":[1]}`, `{"test":1}`,
	} {
		_, err := ParseConfig([]byte(bad))
		if err == nil || !strings.Contains(err.Error(), RebuildHint) {
			t.Errorf("%s: err = %v, want it to contain %q", bad, err, RebuildHint)
		}
	}
}

// A key from a newer gx is ignored with a warning, so a repo ahead of the
// installed gx still loads (its setup still runs).
func TestParseConfigUnknownKeysWarn(t *testing.T) {
	cases := map[string]string{
		`{"test":{"full":"t","newfield":1}}`:                                   `test: unknown field "newfield"`,
		`{"newkind":"x"}`:                                                      `unknown kind "newkind"`,
		`{"test":{"full":"t","limits":{"speed":"1s"}}}`:                        `test: limits: unknown key "speed"`,
		`{"test":{"full":"t","always":[{"command":"a","files":["a"],"x":1}]}}`: `test: always: unknown field "x"`,
		`{"large-files":{"allow":["a"],"x":1}}`:                                `large-files: unknown field "x"`,
		`{"setup":["s"],"test":{"full":"t","future-key":{"a":"b"}}}`:           `test: unknown field "future-key"`,
	}
	for in, want := range cases {
		cfg, extra, err := parseConfig([]byte(in))
		if err != nil {
			t.Errorf("%s: err = %v, want a warning", in, err)
			continue
		}
		if len(extra.warnings) != 1 || !strings.Contains(extra.warnings[0], want) || !strings.Contains(extra.warnings[0], RebuildHint) {
			t.Errorf("%s: warnings = %q, want one naming %q with the rebuild hint", in, extra.warnings, want)
		}
		if strings.Contains(in, `"full":"t"`) && cfg["test"].Full != "t" {
			t.Errorf("%s: test = %+v, want the known fields kept", in, cfg["test"])
		}
	}
}

// gxChecks parses gx's own checks, which must live in the main file.
func gxChecks(t *testing.T) Config {
	t.Helper()
	path, raw, err := RepoChecks("..")
	if err != nil {
		t.Fatal(err)
	}
	if path != MainConfigPath {
		t.Fatalf("gx checks are in %q, want %q", path, MainConfigPath)
	}
	cfg, err := ParseConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestRepoChecksLimits(t *testing.T) {
	cfg := gxChecks(t)
	s := time.Second
	want := Limits{Suite: 10 * time.Minute, Hang: 60 * s, Slow: SlowLimits{"go-test": 20 * s, "vitest": 20 * s, "playwright": 45 * s}}
	if got := cfg["test"].Limits; !reflect.DeepEqual(got, want) {
		t.Errorf("limits = %+v, want %+v", got, want)
	}
}

// A Markdown edit selects no Go package, so only an always entry runs the tests
// that read the skill and agent docs.
func TestRepoChecksGuardSkillText(t *testing.T) {
	cfg := gxChecks(t)
	// Whole words, as ./skills is a prefix of ./skills/skilltext.
	runsBoth := func(e AlwaysEntry) bool {
		words := strings.Fields(e.Command)
		return slices.Contains(words, "./skills") && slices.Contains(words, "./skills/skilltext") &&
			slices.Contains(words, "./skills/skilltext/designtext")
	}
	for file, want := range map[string]bool{
		"skills/gx-investigate/gotchas.md":     true,
		".claude/skills/gx-only-e2es/SKILL.md": true,
		".ai/index.md":                         true,
		".ai/packages.md":                      true,
		".ai/packages-server.md":               true,
		"webui/e2e/CATALOG.md":                 true,
		"docs/web-ui-security.md":              true,
		"README.md":                            false,
	} {
		got := slices.ContainsFunc(cfg["guards"].Always, func(e AlwaysEntry) bool {
			return runsBoth(e) && e.appliesTo([]string{file})
		})
		if got != want {
			t.Errorf("%s: guards run the skill text tests = %v, want %v", file, got, want)
		}
	}
}

func TestRepoChecksWebTypes(t *testing.T) {
	cfg := gxChecks(t)
	const script = "scripts/webtypes-check.sh"
	for file, want := range map[string]bool{
		"server/wire/types.go":       true,
		"server/wire/ops/ops.go":     true,
		"tygo.yaml":                  true,
		"webui/src/generated/ops.ts": true,
		"README.md":                  false,
	} {
		got := slices.ContainsFunc(cfg["guards"].Always, func(e AlwaysEntry) bool {
			return strings.Contains(e.Command, script) && e.appliesTo([]string{file})
		})
		if got != want {
			t.Errorf("%s: guards run the web types check = %v, want %v", file, got, want)
		}
	}
	if full := cfg["guards"].Full; !strings.Contains(full, script) {
		t.Errorf("guards full command = %q, want it to run %s", full, script)
	}

	const rules = "gx brief go-test -run '^(TestGeneratedStringTypesAreAllowlisted|TestGeneratedTypesAreUnique|" +
		"TestTygoCoversWireTypes|TestTygoAgentUnionsMatchGoConsts)$' ./server/wire"
	always := cfg["guards"].Always
	at := slices.IndexFunc(always, func(e AlwaysEntry) bool { return e.Command == rules })
	if at < 0 {
		t.Fatalf("guards always has no %q", rules)
	}
	if typesAt := slices.IndexFunc(always, func(e AlwaysEntry) bool { return strings.Contains(e.Command, script) }); at < typesAt {
		t.Errorf("wire type rules are entry %d, want after the web types check at %d", at, typesAt)
	}
	for file, want := range map[string]bool{
		"server/wire/types.go":       true,
		"server/wire/ops/ops.go":     true,
		"tygo.yaml":                  true,
		"webui/src/generated/ops.ts": true,
		"ralphloop/agent/agent.go":   true,
		"README.md":                  false,
	} {
		if got := always[at].appliesTo([]string{file}); got != want {
			t.Errorf("%s: guards run the wire type rules = %v, want %v", file, got, want)
		}
	}
	if full := cfg["guards"].Full; !strings.Contains(full, script+" && "+rules) {
		t.Errorf("guards full command = %q, want %q after %s", full, rules, script)
	}
}

func TestRepoChecksSetup(t *testing.T) {
	got, err := LoadSetup("..", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"pnpm -C webui exec playwright install chromium webkit"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("setup = %v, want %v", got, want)
	}
}

func TestParseConfigLimits(t *testing.T) {
	s := time.Second
	cases := []struct {
		name, in string
		want     Limits
	}{
		{"slow string", `{"test":{"full":"t","limits":{"suite":"4m","slow":"20s","hang":"60s"}}}`,
			Limits{Suite: 4 * time.Minute, Hang: 60 * s, Slow: SlowLimits{"go-test": 20 * s, "vitest": 20 * s, "playwright": 20 * s}}},
		{"slow map", `{"test":{"full":"t","limits":{"slow":{"go":"5s","vitest":"7s"}}}}`,
			Limits{Slow: SlowLimits{"go-test": 5 * s, "vitest": 7 * s}}},
		{"empty limits", `{"test":{"full":"t","limits":{}}}`, Limits{}},
		{"no limits", `{"test":{"full":"t"}}`, Limits{}},
		{"plain string", `{"test":"t"}`, Limits{}},
	}
	for _, c := range cases {
		cfg, err := ParseConfig([]byte(c.in))
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got := cfg["test"].Limits; !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: limits = %+v, want %+v", c.name, got, c.want)
		}
	}
	bad := map[string]string{
		`{"test":{"full":"t","limits":{"suite":"fast"}}}`:       "suite",
		`{"test":{"full":"t","limits":{"hang":"-1s"}}}`:         "hang",
		`{"test":{"full":"t","limits":{"hang":5}}}`:             "hang",
		`{"test":{"full":"t","limits":{"slow":"x"}}}`:           "slow",
		`{"test":{"full":"t","limits":{"slow":{"go":"x"}}}}`:    "slow",
		`{"test":{"full":"t","limits":{"slow":{"rust":"1s"}}}}`: "rust",
		`{"lint":{"full":"l","limits":{"suite":"1m"}}}`:         "lint",
		`{"lint":{"full":"l","limits":{}}}`:                     "limits",
	}
	for in, key := range bad {
		_, err := ParseConfig([]byte(in))
		if err == nil || !strings.Contains(err.Error(), key) || strings.Contains(err.Error(), "\n") {
			t.Errorf("%s: err = %v, want one line naming %q", in, err, key)
		}
	}
}

func TestSchemaDescribesLimits(t *testing.T) {
	data, err := os.ReadFile("../docs/checks-schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Definitions struct {
			Check struct {
				OneOf []struct {
					Properties map[string]struct {
						AdditionalProperties *bool                      `json:"additionalProperties"`
						Properties           map[string]json.RawMessage `json:"properties"`
					} `json:"properties"`
				} `json:"oneOf"`
			} `json:"check"`
		} `json:"definitions"`
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	var limits *struct {
		AdditionalProperties *bool                      `json:"additionalProperties"`
		Properties           map[string]json.RawMessage `json:"properties"`
	}
	for _, o := range schema.Definitions.Check.OneOf {
		if l, ok := o.Properties["limits"]; ok {
			limits = &l
		}
	}
	if limits == nil {
		t.Fatal("schema has no limits property")
	}
	var got []string
	for k := range limits.Properties {
		got = append(got, k)
	}
	slices.Sort(got)
	if want := []string{"hang", "slow", "suite"}; !slices.Equal(got, want) {
		t.Errorf("limits keys = %v, want %v", got, want)
	}
	if limits.AdditionalProperties == nil || *limits.AdditionalProperties {
		t.Error("limits must set additionalProperties: false")
	}
}

func TestExpandBatchesSplitsUnderLimit(t *testing.T) {
	files := []string{"a", "b", "c", "d"}
	got := expandBatches("echo {files}", files, len("echo ")+2*4)
	if len(got) != 2 || got[0] != "echo 'a' 'b'" || got[1] != "echo 'c' 'd'" {
		t.Errorf("batches = %q", got)
	}
	if got := expandBatches("true", files, 1); len(got) != 1 {
		t.Errorf("command without {files}: %q", got)
	}
	if got := expandBatches("echo {files}", []string{"it's"}, 1); got[0] != `echo 'it'\''s'` {
		t.Errorf("quoting = %q", got)
	}
}

func repoWithChecks(t *testing.T, checks string) string {
	t.Helper()
	repo := testutil.TempRepo(t)
	testutil.Mkdir(t, filepath.Join(repo, ".gx"))
	testutil.WriteFile(t, repo, ".gx/checks.json", checks)
	testutil.CommitAll(t, repo, "checks")
	return repo
}

func TestRunGuardsFirst(t *testing.T) {
	cases := []struct {
		name        string
		mode        Mode
		since       string
		kinds       []string
		guardsFail  bool
		lintFail    bool
		testsOnRed  bool
		wantSkipped string // the skip reason of test; empty means test runs
	}{
		{name: "changed, guards fail, tests on red guards", mode: ModeChanged, guardsFail: true, testsOnRed: true},
		{name: "changed, guards fail", mode: ModeChanged, guardsFail: true, wantSkipped: SkipGuardsFailed},
		{name: "since, guards fail", mode: ModeSince, since: "HEAD~1", guardsFail: true, wantSkipped: SkipGuardsFailed},
		{name: "changed, guards pass", mode: ModeChanged},
		{name: "since, guards pass", mode: ModeSince, since: "HEAD~1"},
		{name: "staged, guards fail", mode: ModeStaged, guardsFail: true},
		{name: "full, guards fail", mode: ModeFull, guardsFail: true},
		{name: "kind test only", mode: ModeChanged, kinds: []string{"test"}, guardsFail: true},
		{name: "changed, lint fails", mode: ModeChanged, lintFail: true, wantSkipped: SkipLintFailed},
		{name: "since, lint fails", mode: ModeSince, since: "HEAD~1", lintFail: true, wantSkipped: SkipLintFailed},
		{name: "changed, lint and guards fail", mode: ModeChanged, lintFail: true, guardsFail: true, wantSkipped: SkipGuardsFailed},
		{name: "changed, lint fails, tests on red guards", mode: ModeChanged, lintFail: true, testsOnRed: true},
		{name: "staged, lint fails", mode: ModeStaged, lintFail: true},
		{name: "full, lint fails", mode: ModeFull, lintFail: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			marks := t.TempDir()
			mark := func(name string) string { return "'" + filepath.Join(marks, name) + "'" }
			guards := "touch " + mark("guards")
			if tc.guardsFail {
				guards += "; exit 1"
			}
			lint := "touch " + mark("lint")
			if tc.lintFail {
				lint += "; exit 1"
			}
			checks, err := json.Marshal(map[string]any{
				"format": false,
				"lint":   lint,
				"guards": guards,
				// Records whether guards had ended when the test command started.
				"test":      "if [ -e " + mark("guards") + " ]; then touch " + mark("after-guards") + "; fi; touch " + mark("test"),
				"typecheck": "touch " + mark("typecheck"),
			})
			if err != nil {
				t.Fatal(err)
			}
			repo := repoWithChecks(t, string(checks))
			testutil.WriteFile(t, repo, "committed.txt", "x")
			testutil.CommitAll(t, repo, "change")
			testutil.WriteFile(t, repo, "staged.txt", "x")
			testutil.MustGitExported(t, repo, "add", "staged.txt")

			data := t.TempDir()
			res, err := Run(Options{Dir: repo, DataDir: data, Mode: tc.mode, Since: tc.since, Kinds: tc.kinds, TestsOnRedGuards: tc.testsOnRed, Env: []string{"PATH=" + os.Getenv("PATH")}})
			if err != nil {
				t.Fatal(err)
			}
			recs, err := ReadRecords(data, ProjectIn("", repo))
			if err != nil || len(recs) != 1 {
				t.Fatalf("records = %+v, err %v", recs, err)
			}
			for _, k := range recs[0].Kinds {
				if k.Kind == "test" && k.SkipReason != tc.wantSkipped {
					t.Errorf("record skip reason = %q, want %q", k.SkipReason, tc.wantSkipped)
				}
			}
			if tc.kinds == nil && (tc.guardsFail || tc.lintFail) && res.Exit != ExitFail {
				t.Errorf("exit = %d, want %d", res.Exit, ExitFail)
			}
			ran := func(name string) bool {
				_, err := os.Stat(filepath.Join(marks, name))
				return err == nil
			}
			test := res.Kinds[len(res.Kinds)-1]
			if tc.wantSkipped != "" {
				if ran("test") || test.Status != StatusSkip || test.Reason != tc.wantSkipped {
					t.Errorf("test ran = %v, result = %+v, want a skip for %q", ran("test"), test, tc.wantSkipped)
				}
				if !strings.Contains(res.Render(), tc.wantSkipped) {
					t.Errorf("summary lacks %q:\n%s", tc.wantSkipped, res.Render())
				}
				wantCmd := "gx check --tests-on-red-guards"
				if tc.since != "" {
					wantCmd += " --since " + tc.since
				}
				if !strings.Contains(res.Render(), "run: "+wantCmd+"\n") {
					t.Errorf("summary lacks the rerun command %q:\n%s", wantCmd, res.Render())
				}
			} else if !ran("test") || test.Status != StatusPass {
				t.Errorf("test ran = %v, result = %+v, want a pass", ran("test"), test)
			}
			if tc.wantSkipped == "" && strings.Contains(res.Render(), "--tests-on-red-guards") {
				t.Errorf("summary names --tests-on-red-guards without a skip:\n%s", res.Render())
			}
			if tc.kinds != nil {
				return
			}
			if !ran("lint") || !ran("typecheck") {
				t.Errorf("lint ran = %v, typecheck ran = %v, want both", ran("lint"), ran("typecheck"))
			}
			if (tc.mode == ModeChanged || tc.mode == ModeSince) && !tc.guardsFail && tc.wantSkipped == "" && !ran("after-guards") {
				t.Error("test started before guards ended")
			}
		})
	}
}

func TestRunBatchesTogetherListEveryFile(t *testing.T) {
	repo := repoWithChecks(t, `{"format":"echo {files}"}`)
	var want []string
	for _, n := range []string{"one.txt", "two.txt", "three.txt", "four.txt"} {
		testutil.WriteFile(t, repo, n, n)
		want = append(want, n)
	}
	res, err := Run(Options{Dir: repo, DataDir: t.TempDir(), ArgLimit: 40})
	if err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(res.Kinds[0].Log)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Count(string(log), "\n"); lines < 2 {
		t.Errorf("want several batches, got %d:\n%s", lines, log)
	}
	for _, n := range want {
		if !strings.Contains(string(log), n) {
			t.Errorf("log lacks %s:\n%s", n, log)
		}
	}
}

// runFakeVitest runs the test kind on a web package whose vitest prints report
// and fails.
func runFakeVitest(t *testing.T, report string) Result {
	t.Helper()
	repo := testutil.TempRepo(t)
	web := filepath.Join(repo, "webui")
	bin := filepath.Join(web, "node_modules", ".bin")
	testutil.Mkdir(t, bin)
	testutil.WriteFile(t, web, "package.json", `{"devDependencies":{"vitest":"1"}}`)
	testutil.WriteFile(t, web, "pnpm-lock.yaml", "")
	testutil.WriteFile(t, repo, ".gitignore", "node_modules\n")
	testutil.WriteFile(t, bin, "vitest", "#!/bin/sh\necho '"+report+"'\nexit 1\n")
	if err := os.Chmod(filepath.Join(bin, "vitest"), 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.CommitAll(t, repo, "web package")
	testutil.WriteFile(t, web, "a.test.ts", "")
	// brief.LookPath needs the package manager to exist, though brief runs the
	// tool from node_modules.
	pm := t.TempDir()
	testutil.WriteFile(t, pm, "pnpm", "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(pm, "pnpm"), 0o755); err != nil {
		t.Fatal(err)
	}

	res, err := Run(Options{Dir: repo, DataDir: t.TempDir(), Kinds: []string{"test"}, Env: []string{"PATH=" + pm + string(os.PathListSeparator) + os.Getenv("PATH")}})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestRunDefaultGoStepNamesTheTestsAPackageNeverFinished(t *testing.T) {
	repo := testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "go.mod", "module example.com/tiny\n\ngo 1.21\n")
	testutil.CommitAll(t, repo, "module")
	testutil.WriteFile(t, repo, "p_test.go", "package p\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestQuits(t *testing.T) { os.Exit(1) }\n")

	res, err := Run(Options{Dir: repo, DataDir: t.TempDir(), Kinds: []string{"test"}, Env: os.Environ()})
	if err != nil {
		t.Fatal(err)
	}
	k := res.Kinds[0]
	if want := []string{"example.com/tiny package failed"}; !slices.Equal(k.Failures, want) {
		t.Fatalf("failures = %q, want %q (kind %+v)", k.Failures, want, k)
	}
	if want := "started and never finished: TestQuits"; k.Unfinished["example.com/tiny package failed"] != want {
		t.Errorf("unfinished = %q, want %q", k.Unfinished, want)
	}
}

func TestRunCutsAHugeVitestCause(t *testing.T) {
	res := runFakeVitest(t, `{"numTotalTestSuites":1,"numTotalTests":1,"testResults":[{"name":"a.test.ts","status":"failed","assertionResults":[{"fullName":"adds","status":"failed","failureMessages":["Error: `+strings.Repeat("g", 2500)+`"]}]}]}`)
	k := res.Kinds[0]
	want := "Error: " + strings.Repeat("g", 1993) + "[507 more chars cut, search the log: " + k.Log + "]"
	if len(k.Causes) != 1 || k.Causes[0] != want {
		t.Errorf("causes = %q, want %q", k.Causes, want)
	}
}

func TestRunNodeStepInSubpackageRecordsC(t *testing.T) {
	res := runFakeVitest(t, `{"numTotalTestSuites":1,"numTotalTests":1,"testResults":[{"name":"a.test.ts","status":"failed","assertionResults":[{"fullName":"adds","status":"failed","failureMessages":["boom"]}]}]}`)
	log, err := os.ReadFile(res.Kinds[0].Log)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"$ gx brief -C webui vitest related ", "re-run only the failing tests: gx brief -C webui vitest "} {
		if !strings.Contains(string(log), want) {
			t.Errorf("log lacks %q:\n%s", want, log)
		}
	}
}

func TestRunGoStepHoldsCacheGate(t *testing.T) {
	repo := testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "pkg/a.go", "package pkg\n")
	bin := t.TempDir()
	started := filepath.Join(t.TempDir(), "started")
	release := filepath.Join(t.TempDir(), "release")
	testutil.WriteFile(t, bin, "go", "#!/bin/sh\ntouch '"+started+"'\nwhile [ ! -e '"+release+"' ]; do sleep 0.02; done\n")
	if err := os.Chmod(filepath.Join(bin, "go"), 0o755); err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	stateDir := filepath.Join(t.TempDir(), "state")

	done := make(chan error)
	go func() {
		_, err := Run(Options{Dir: repo, DataDir: t.TempDir(), StateDir: stateDir, Kinds: []string{"test"}, Env: env})
		done <- err
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("go step never started")
		}
		time.Sleep(20 * time.Millisecond)
	}
	gate := gocachegate.Deps{Cap: 150 * time.Millisecond, Scan: func() (bool, error) { return false, nil }, Logf: func(string, ...any) {}}
	probe := func() bool {
		rel, capPassed, err := gate.WaitExclusive(context.Background(), stateDir)
		if err != nil {
			t.Fatal(err)
		}
		rel()
		return capPassed
	}
	if !probe() {
		t.Error("gate not held while the go step runs")
	}
	if err := os.WriteFile(release, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if probe() {
		t.Error("gate still held after the go step ended")
	}
}

func TestRunGoStepRetriesLostCache(t *testing.T) {
	for _, tc := range []struct {
		failures  int
		wantExit  int
		wantCalls int
	}{{1, 0, 2}, {2, 1, 2}} {
		repo := testutil.TempRepo(t)
		testutil.WriteFile(t, repo, "pkg/a.go", "package pkg\n")
		bin := t.TempDir()
		calls := filepath.Join(t.TempDir(), "calls")
		testutil.WriteFile(t, bin, "go", "#!/bin/sh\necho x >> '"+calls+"'\nn=$(wc -l < '"+calls+"')\n"+
			"if [ \"$n\" -le "+string(rune('0'+tc.failures))+" ]; then echo 'a.go:1:1: could not import fmt (open /c/go-build/ab/cd-d: no such file or directory)'; exit 1; fi\n")
		if err := os.Chmod(filepath.Join(bin, "go"), 0o755); err != nil {
			t.Fatal(err)
		}
		env := append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		res, err := Run(Options{Dir: repo, DataDir: t.TempDir(), StateDir: filepath.Join(t.TempDir(), "state"), Kinds: []string{"test"}, Env: env})
		if err != nil {
			t.Fatal(err)
		}
		if res.Exit != tc.wantExit {
			t.Errorf("failures=%d: exit = %d, want %d", tc.failures, res.Exit, tc.wantExit)
		}
		data, err := os.ReadFile(calls)
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(data), "\n"); n != tc.wantCalls {
			t.Errorf("failures=%d: go ran %d times, want %d", tc.failures, n, tc.wantCalls)
		}
	}
}

func TestRunFullFormatFailsOnDriftWithoutWriting(t *testing.T) {
	repo := testutil.TempRepo(t)
	const drifted = "package pkg\nfunc  A( ) {}\n"
	testutil.WriteFile(t, repo, "pkg/a.go", drifted)
	testutil.CommitAll(t, repo, "drift")
	res, err := Run(Options{Dir: repo, DataDir: t.TempDir(), Mode: ModeFull, Kinds: []string{"format"}, Env: []string{"PATH=" + os.Getenv("PATH")}})
	if err != nil {
		t.Fatal(err)
	}
	k := res.Kinds[0]
	if res.Exit != ExitFail || k.Status != StatusFail {
		t.Fatalf("exit %d, kind %+v", res.Exit, k)
	}
	if !slices.ContainsFunc(k.Failures, func(f string) bool { return strings.Contains(f, "pkg/a.go") }) {
		t.Errorf("failures do not name the file: %q", k.Failures)
	}
	got, err := os.ReadFile(filepath.Join(repo, "pkg/a.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != drifted {
		t.Errorf("full format rewrote the file:\n%s", got)
	}
}

func TestRunFailingBatchFailsTheKind(t *testing.T) {
	repo := repoWithChecks(t, `{"format":"for f in {files}; do test \"$f\" != 'three.txt' || exit 1; done"}`)
	for _, n := range []string{"one.txt", "two.txt", "three.txt", "four.txt"} {
		testutil.WriteFile(t, repo, n, n)
	}
	res, err := Run(Options{Dir: repo, DataDir: t.TempDir(), ArgLimit: 80})
	if err != nil {
		t.Fatal(err)
	}
	if res.Exit != ExitFail || res.Kinds[0].Status != StatusFail {
		t.Errorf("exit %d, kind %+v", res.Exit, res.Kinds[0])
	}
}
