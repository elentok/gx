package ticketsdraft

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// contextFixture drafts draftPlan and adds a helper to cmd/alpha_test.go.
func contextFixture(t *testing.T) (d Deps, manifest string) {
	t.Helper()
	d, plan, manifest := draftSetup(t, draftPlan)
	cwd, _ := d.Getwd()
	alpha := filepath.Join(cwd, "cmd", "alpha_test.go")
	helper := "\nfunc newAlphaFixture(t *testing.T, n int) string { return \"\" }\n"
	if err := os.WriteFile(alpha, []byte(readFile(t, alpha)+helper), 0o644); err != nil {
		t.Fatal(err)
	}
	mustDraft(t, d, plan, manifest)
	return d, manifest
}

func runContext(t *testing.T, d Deps, manifest, pointers string, extra ...string) (string, error) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "pointers.txt")
	if err := os.WriteFile(file, []byte(pointers), 0o644); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	d.Env.Stdout = &out
	args := append([]string{"tickets", "draft", "context", "mine:demo-impl", "--pointers", file, "--manifest", manifest}, extra...)
	err := execute(t, args, d)
	return out.String(), err
}

func TestTicketsDraftContext_DigestsSymbolsRangesAndPackage(t *testing.T) {
	d, manifest := contextFixture(t)
	out, err := runContext(t, d, manifest, `
alpha:
  cmd/sym.go:runAlpha
  cmd/sym.go:3-4
`)
	if err != nil {
		t.Fatalf("context: %v\n%s", err, out)
	}
	for _, want := range []string{
		"## alpha\n",
		"- cmd/sym.go: 8 lines,",
		"runAlpha (cmd/sym.go:3):\n    func runAlpha()\n",
		"callers: rg result, not verified: ",
		"cmd/sym.go:8",
		"    3| func runAlpha() {}\n    4| func runBeta() {}\n",
		"package cmd: test files: alpha_test.go (",
		"helper func newAlphaFixture(t *testing.T, n int) string (cmd/alpha_test.go:",
		"Not read: none\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "TestAlpha") {
		t.Errorf("a test entry point is not a helper:\n%s", out)
	}
}

func TestTicketsDraftContext_SharedPointersAreBuiltOnce(t *testing.T) {
	d, manifest := contextFixture(t)
	out, err := runContext(t, d, manifest, "alpha:\n  cmd/sym.go:runAlpha\nbeta:\n  cmd/sym.go:runAlpha\n")
	if err != nil {
		t.Fatalf("context: %v\n%s", err, out)
	}
	if n := strings.Count(out, "callers:"); n != 1 {
		t.Errorf("callers built %d times:\n%s", n, out)
	}
	for _, want := range []string{"- cmd/sym.go:runAlpha: same as ticket alpha above", "package cmd: tests and helpers as in ticket alpha above"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestTicketsDraftContext_NotReadListsUnresolvedPointers(t *testing.T) {
	d, manifest := contextFixture(t)
	out, err := runContext(t, d, manifest, "alpha:\n  cmd/gone.go\n  cmd/sym.go:NoSuch\n  cmd/sym.go:90-95\n  cmd/sym.go:runBeta\n")
	if err != nil {
		t.Fatalf("context: %v\n%s", err, out)
	}
	for _, want := range []string{
		"Not read:\n- cmd/gone.go: no such file\n",
		"- cmd/sym.go:NoSuch: no declaration of `NoSuch`\n",
		"- cmd/sym.go:90-95: range 90-95 is outside the file (8 lines)\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if notRead := out[strings.Index(out, "Not read:"):]; strings.Contains(notRead, "runBeta") {
		t.Errorf("a resolved pointer is listed as not read:\n%s", out)
	}
}

func TestTicketsDraftContext_FileSlugFilterAndErrors(t *testing.T) {
	d, manifest := contextFixture(t)
	out, err := runContext(t, d, manifest, "alpha:\n  cmd/sym.go\nbeta:\n  cmd/alpha_test.go\n", "beta")
	if err != nil {
		t.Fatalf("context: %v\n%s", err, out)
	}
	if strings.Contains(out, "## alpha") || !strings.Contains(out, "## beta") {
		t.Errorf("slug filter:\n%s", out)
	}
	for name, c := range map[string]struct{ pointers, want string }{
		"unknown ticket": {"nope:\n  cmd/sym.go\n", `"nope", which is not a drafted ticket`},
		"orphan pointer": {"cmd/sym.go\n", "comes before any `<slug>:` line"},
	} {
		if _, err := runContext(t, d, manifest, c.pointers); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
	if _, err := runContext(t, d, manifest, "alpha:\n  cmd/sym.go\n", "gamma"); err == nil || !strings.Contains(err.Error(), `no block for "gamma"`) {
		t.Errorf("filter on a ticket with no block: %v", err)
	}
}

func TestTicketsDraftContext_GoplsCallersWhenAvailable(t *testing.T) {
	d, manifest := contextFixture(t)
	onlyTools(t, true, "rg", "git")
	out, err := runContext(t, d, manifest, "alpha:\n  cmd/sym.go:runAlpha\n")
	if err != nil {
		t.Fatalf("context: %v\n%s", err, out)
	}
	if !strings.Contains(out, "callers: verified at ") || !strings.Contains(out, "cmd/sym.go:8") {
		t.Errorf("gopls callers:\n%s", out)
	}
}

func TestParsePointer(t *testing.T) {
	for in, want := range map[string]pointer{
		"a/b.go":       {File: "a/b.go"},
		"a/b.go:Run":   {File: "a/b.go", Symbol: "Run"},
		"a/b.go:T.Run": {File: "a/b.go", Symbol: "T.Run"},
		"a/b.go:12-40": {File: "a/b.go", From: 12, To: 40},
		"a/b.go:12":    {File: "a/b.go", From: 12, To: 12},
	} {
		if got := parsePointer(in); got != want {
			t.Errorf("parsePointer(%q) = %+v, want %+v", in, got, want)
		}
	}
}

func TestGoDeclHead(t *testing.T) {
	src := []byte("package p\n\ntype T struct{ A int }\n\nfunc (t *T) Run(x int) error {\n\treturn nil\n}\n\nvar V = 1\n")
	for name, want := range map[string]string{
		"T":     "type T struct{ A int }",
		"T.Run": "func (t *T) Run(x int) error",
		"V":     "var V = 1",
	} {
		if _, got, ok := goDeclHead(src, name); !ok || got != want {
			t.Errorf("goDeclHead(%q) = %q, %v, want %q", name, got, ok, want)
		}
	}
	if _, _, ok := goDeclHead(src, "U.Run"); ok {
		t.Error("U.Run found")
	}
}
