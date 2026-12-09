package ticketsdraft

import (
	"encoding/json"
	"os"
	"os/exec"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/config"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
  cmd/alpha_test.go
`)
	if err != nil {
		t.Fatalf("context: %v\n%s", err, out)
	}
	for _, want := range []string{
		"## alpha\n",
		"- cmd/sym.go: 8 lines,",
		"package cmd: test files: alpha_test.go (",
		"runAlpha (cmd/sym.go:3):\n    func runAlpha()\n",
		"callers: rg result, not verified: cmd/sym.go:8;",
		"    3| func runAlpha() {}\n    4| func runBeta() {}\n",
		"package cmd: test files: alpha_test.go (",
		"helper func newAlphaFixture(t *testing.T, n int) string (cmd/alpha_test.go:",
		"Not read: none\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "callers: rg result, not verified: cmd/sym.go:3") {
		t.Errorf("the declaration line is not a caller:\n%s", out)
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

const tsFixture = `import { useState } from "react"

export interface RowProps {
  id: string
  onPick(id: string): void
}

export function Row({ id, onPick }: RowProps) {
  return <button onClick={() => onPick(id)}>{id}</button>
}

export const formatId = (id: string,
  width = 8): string => {
  return id.padStart(width)
}

export type Mode = "a" | "b"

export class Store {
  private items: string[] = []
  async load(
    key: string,
  ): Promise<void> {
    this.items.push(key)
  }
}
`

const tsTest = `import { Row } from "./Row"

function renderRow(id: string) {
  return Row({ id, onPick: () => {} })
}

const makeProps = (id: string) => ({ id })

describe("Row", () => {})
`

func tsContextFixture(t *testing.T) (Deps, string) {
	t.Helper()
	d, manifest := contextFixture(t)
	cwd, _ := d.Getwd()
	dir := filepath.Join(cwd, "webui", "src")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"Row.tsx":      tsFixture,
		"Row.test.tsx": tsTest,
		"List.tsx":     "import { Row, formatId } from \"./Row\"\nexport const List = () => <Row id={formatId(\"x\")} onPick={() => {}} />\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return d, manifest
}

func TestTicketsDraftContext_TypeScriptSymbols(t *testing.T) {
	d, manifest := tsContextFixture(t)
	out, err := runContext(t, d, manifest, `
alpha:
  webui/src/Row.tsx:Row
  webui/src/Row.tsx:formatId
  webui/src/Row.tsx:Mode
  webui/src/Row.tsx:Store.load
  webui/src/Row.tsx:Store
  webui/src/Row.tsx:9-10
`)
	if err != nil {
		t.Fatalf("context: %v\n%s", err, out)
	}
	for _, want := range []string{
		"Row (webui/src/Row.tsx:8):\n    export function Row({ id, onPick }: RowProps)\n    export interface RowProps {\n      id: string\n      onPick(id: string): void\n    }\n",
		"usages: rg result, not verified: ",
		"webui/src/List.tsx:",
		"formatId (webui/src/Row.tsx:12):\n    export const formatId = (id: string, width = 8): string =>\n",
		"Mode (webui/src/Row.tsx:17):\n    export type Mode = \"a\" | \"b\"\n",
		"Store.load (webui/src/Row.tsx:21):\n    async load(key: string): Promise<void>\n",
		"Store (webui/src/Row.tsx:19):\n    export class Store {",
		"    9|   return <button",
		"directory webui/src: test files: Row.test.tsx (",
		"helper function renderRow(id: string) (webui/src/Row.test.tsx:3)",
		"helper const makeProps = (id: string) =>",
		"Not read: none\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Mode (webui/src/Row.tsx:17):\n    export type Mode = \"a\" | \"b\"\n    \n") {
		t.Errorf("a type with no semicolon runs on into the next declaration:\n%s", out)
	}
	if strings.Contains(out, "describe") {
		t.Errorf("describe is not a helper:\n%s", out)
	}
	// The declaration line is not its own usage.
	if strings.Contains(out, "usages: rg result, not verified: webui/src/Row.tsx:12,") {
		t.Errorf("usages lists the declaration:\n%s", out)
	}
}

func TestTicketsDraftContext_TypeScriptNotReadAndSharedOnce(t *testing.T) {
	d, manifest := tsContextFixture(t)
	out, err := runContext(t, d, manifest, "alpha:\n  webui/src/Row.tsx:Missing\n  webui/src/Row.tsx:Store.nope\n  webui/src/Row.tsx:formatId\nbeta:\n  webui/src/Row.tsx:formatId\n  webui/src/Gone.ts\n")
	if err != nil {
		t.Fatalf("context: %v\n%s", err, out)
	}
	for _, want := range []string{
		"- webui/src/Row.tsx:Missing: no declaration of `Missing`\n",
		"- webui/src/Row.tsx:Store.nope: no declaration of `Store.nope`\n",
		"- webui/src/Row.tsx:formatId: same as ticket alpha above",
		"- webui/src/Gone.ts: no such file\n",
		"package webui/src: tests and helpers as in ticket alpha above",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if n := strings.Count(out, "usages:"); n != 1 {
		t.Errorf("usages built %d times:\n%s", n, out)
	}
}

func TestTsDeclHead(t *testing.T) {
	src := []byte(tsFixture)
	if _, _, ok := tsDeclHead(src, "RowProps.nope"); ok {
		t.Error("a missing member was found")
	}
	if line, got, ok := tsDeclHead(src, "RowProps.onPick"); !ok || line != 5 || got != "onPick(id: string): void" {
		t.Errorf("RowProps.onPick = %d %q %v", line, got, ok)
	}
}

func TestTicketsDraftContext_HelpersComeFromTheOwnTestFileOnly(t *testing.T) {
	d, manifest := tsContextFixture(t)
	cwd, _ := d.Getwd()
	other := "function renderOther(x: number) { return x }\n"
	if err := os.WriteFile(filepath.Join(cwd, "webui", "src", "Other.test.tsx"), []byte(other), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runContext(t, d, manifest, "alpha:\n  webui/src/Row.tsx\n  webui/src/List.tsx\n  cmd/sym.go\n")
	if err != nil {
		t.Fatalf("context: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Other.test.tsx (") || !strings.Contains(out, "helper function renderRow") {
		t.Errorf("want the test file list and Row's helpers:\n%s", out)
	}
	for _, bad := range []string{"renderOther", "newAlphaFixture"} {
		if strings.Contains(out, bad) {
			t.Errorf("%s is no helper of a pointed-at file:\n%s", bad, out)
		}
	}
}

func TestTicketsDraftContext_FileHeaderOncePerTicketAndLongSignaturesOneLine(t *testing.T) {
	d, manifest := tsContextFixture(t)
	cwd, _ := d.Getwd()
	long := "export function render(\n" + strings.Repeat("  parameterNumberOne: string,\n", 8) + "): void {}\n"
	if err := os.WriteFile(filepath.Join(cwd, "webui", "src", "Long.tsx"), []byte(long), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runContext(t, d, manifest, "alpha:\n  webui/src/Row.tsx:Row\n  webui/src/Row.tsx:formatId\n  webui/src/Long.tsx:render\nbeta:\n  webui/src/Row.tsx:Mode\n")
	if err != nil {
		t.Fatalf("context: %v\n%s", err, out)
	}
	if n := strings.Count(out, "- webui/src/Row.tsx: 26 lines"); n != 2 {
		t.Errorf("Row.tsx header printed %d times, want once per ticket (2):\n%s", n, out)
	}
	var sig string
	for l := range strings.SplitSeq(out, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "export function render(") {
			sig = l
		}
	}
	if !strings.HasSuffix(sig, " ...") || len(sig) > 140 || !strings.Contains(sig, "render(parameterNumberOne: string, parameterNumberOne") {
		t.Errorf("long signature = %q", sig)
	}
}

// slowGopls puts a gopls on PATH that waits for delay, then prints one reference.
func slowGopls(t *testing.T, delay string) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\nsleep " + delay + "\necho \"$PWD/cmd/sym.go:8:22-30\"\n"
	if err := os.WriteFile(filepath.Join(dir, "gopls"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"sleep", "echo"} {
		if p, err := exec.LookPath(tool); err == nil {
			_ = os.Symlink(p, filepath.Join(dir, tool))
		}
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

func TestCallerFinder_FirstGoplsCallHasItsOwnBudget(t *testing.T) {
	slowGopls(t, "1")
	pos := position{"cmd/sym.go", 3, 6}
	newFinder := func(first, total time.Duration) *callerFinder {
		f := newCallerFinder(t.TempDir(), "abc", os.Environ(), false)
		f.goplsFirst, f.goplsTotal = first, total
		return f
	}
	// A short first budget fails the first call.
	short := newFinder(200*time.Millisecond, 10*time.Second)
	if _, err := short.cachedReferences(pos); err == nil {
		t.Error("first call finished inside a 200ms first-call budget")
	}
	// A long first budget lets it finish, and the next call runs on the run's total.
	long := newFinder(10*time.Second, 20*time.Second)
	if _, err := long.cachedReferences(pos); err != nil {
		t.Fatalf("first call: %v", err)
	}
	if _, err := long.cachedReferences(position{"cmd/sym.go", 4, 6}); err != nil {
		t.Errorf("second call: %v", err)
	}
	if !long.firstDeadline.Before(long.goplsDeadline) {
		t.Errorf("first deadline %v is not before the run deadline %v", long.firstDeadline, long.goplsDeadline)
	}
	if f := newContextFinder(t.TempDir(), "abc", nil, false); f.goplsFirst != contextGoplsFirst || f.goplsTotal != contextGoplsTotal || !f.dropDecl {
		t.Errorf("context finder = %+v", f)
	}
	if f := newCallerFinder(t.TempDir(), "abc", nil, false); f.goplsFirst != 0 || f.goplsTotal != 0 || f.dropDecl {
		t.Errorf("draft finder changed: %+v", f)
	}
}

func lspLogPath(t *testing.T, env []string) string {
	t.Helper()
	state, err := config.DirsFrom(env).StateDir()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(state, "logs", lspCallLog)
}

func readLSPLog(t *testing.T, env []string) []lspCall {
	t.Helper()
	var calls []lspCall
	for l := range strings.SplitSeq(strings.TrimSpace(readFile(t, lspLogPath(t, env))), "\n") {
		var c lspCall
		if err := json.Unmarshal([]byte(l), &c); err != nil {
			t.Fatalf("log line %q: %v", l, err)
		}
		calls = append(calls, c)
	}
	return calls
}

func TestCallerFinder_RunsGoplsInProcessAndLogsEachCall(t *testing.T) {
	onlyTools(t, true, "rg", "git") // the fake that loggingGopls rewrites, never the real gopls
	log := loggingGopls(t, "echo \"$PWD/cmd/sym.go:8:22-30\"\n")
	env := cmdtest.EnvFor(t)
	f := newCallerFinder(t.TempDir(), "abc123", env, false)
	for _, pos := range []position{{"cmd/sym.go", 3, 6}, {"cmd/sym.go", 4, 6}} {
		if _, err := f.cachedReferences(pos); err != nil {
			t.Fatal(err)
		}
	}
	// A cached position runs no gopls and adds no line.
	if _, err := f.cachedReferences(position{"cmd/sym.go", 3, 6}); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, log); got != "references cmd/sym.go:3:6\nreferences cmd/sym.go:4:6\n" {
		t.Errorf("gopls args:\n%s", got)
	}
	calls := readLSPLog(t, env)
	if len(calls) != 2 {
		t.Fatalf("log has %d lines, want 2: %+v", len(calls), calls)
	}
	c := calls[0]
	if c.Tool != "gopls" || c.Subcommand != "references" || c.Position != "cmd/sym.go:3:6" || c.Status != "ok" ||
		c.FallbackRg || c.Cwd != f.root || c.Commit != "abc123" || c.Time.IsZero() || c.DurationMS < 0 {
		t.Errorf("log line = %+v", c)
	}
}

func TestCallerFinder_LogsATimeoutAsAFallbackToRg(t *testing.T) {
	slowGopls(t, "2")
	env := cmdtest.EnvFor(t)
	f := newCallerFinder(t.TempDir(), "abc", env, false)
	f.goplsFirst, f.goplsTotal = 200*time.Millisecond, time.Second
	if _, ok := f.goplsCallers(position{"cmd/sym.go", 3, 6}); ok {
		t.Fatal("gopls answered inside 200ms")
	}
	calls := readLSPLog(t, env)
	if len(calls) != 1 || calls[0].Status != "timeout" || !calls[0].FallbackRg || calls[0].Error == "" {
		t.Errorf("log = %+v", calls)
	}
	if f.gopls {
		t.Error("gopls stays on after a timeout")
	}
}

func TestCallerFinder_AGoplsLogWriteErrorIsIgnored(t *testing.T) {
	onlyTools(t, true, "rg", "git")
	loggingGopls(t, "echo \"$PWD/cmd/sym.go:8:22-30\"\n")
	env := cmdtest.EnvFor(t)
	// A file where the logs directory belongs makes every write fail.
	state, err := config.DirsFrom(env).StateDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "logs"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	f := newCallerFinder(t.TempDir(), "abc", env, false)
	if _, err := f.cachedReferences(position{"cmd/sym.go", 3, 6}); err != nil {
		t.Errorf("a log write error failed the call: %v", err)
	}
}

func TestNoLSPFlagAndItsDeprecatedAlias(t *testing.T) {
	for _, c := range []*cobra.Command{New(Deps{}), newContextCmd(Deps{})} {
		for _, args := range [][]string{{"--no-lsp"}, {"--no-gopls"}} {
			if err := c.ParseFlags(args); err != nil {
				t.Fatalf("%s %v: %v", c.Name(), args, err)
			}
			for _, name := range []string{"no-lsp", "no-gopls"} {
				if got, _ := c.Flags().GetBool(name); !got {
					t.Errorf("%s %v leaves --%s false", c.Name(), args, name)
				}
			}
			_ = c.Flags().Set("no-lsp", "false")
		}
		alias := c.Flags().Lookup("no-gopls")
		if alias == nil || !alias.Hidden || alias.Deprecated == "" {
			t.Errorf("%s: --no-gopls = %+v, want hidden and deprecated", c.Name(), alias)
		}
		if strings.Contains(c.UsageString(), "no-gopls") {
			t.Errorf("%s help lists the hidden alias:\n%s", c.Name(), c.UsageString())
		}
		if !strings.Contains(c.UsageString(), "never a language server") {
			t.Errorf("%s help:\n%s", c.Name(), c.UsageString())
		}
	}
}
