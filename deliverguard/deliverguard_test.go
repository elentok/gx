// Package deliverguard holds the repo-wide guard against a second "type and
// press Enter" implementation. Text reaches a session through agentrunner/deliver
// only; any other non-test code that types, pastes or presses submit must sit in
// the allowlist below, with a reason.
//
// The scan uses syntax to recognize literals and runtime arguments to SendKeys.
// For possible constant expressions, go/types checks the package, loading its
// imports only if it could not determine the value from local files. Imports come
// from the compiler's export data (one `go list -export` per run).
package deliverguard

import (
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/elentok/gx/testutil/repofiles"
)

const submitKey = "\r"

// allowed maps a file, or a directory ending in "/", to why it may type, paste or
// press submit. An entry that covers no flagged call fails: the list only shrinks.
var allowed = map[string]string{
	"nativerunner/holder/":           "the holder client and its server side",
	"agentrunner/deliver/":           "the one production Target over the holder client",
	"claudedoctor/imagepaste.go":     "the doctor's image-paste diagnostic, not a prompt send",
	"server/sessions/prompt/keys.go": "the person-input relay: a person's typed text through the web",
	"server/sessions/webattach/":     "the web attach relay",
	"ui/agents/terminal/attach.go":   "the TUI attach relay",
	"agentrunner/screen/screen.go":   "the emulator's own Paste, not a holder call",
	"harness/typing.go":              "the harness typing object; ClearKey delegates and sends nothing",
	"nativerunner/pty_relay.go":      "the PTY person-input relay clears a lone i the vim probe typed",
}

// One file set and importer for the whole run: the importer caches the packages
// it has loaded, so later packages import for free.
var (
	fset           = token.NewFileSet()
	sharedImporter = importer.ForCompiler(fset, "gc", openExport)
)

// exports maps an import path to its export data file. It lists the whole repo,
// not the imports of one scan, so that one go list serves every scan in the run.
// The fixture is named because "./..." leaves out testdata.
var exports = sync.OnceValues(func() (map[string]string, error) {
	return listExports("./...", "./deliverguard/testdata/keys")
})

// listExports builds the export data of the packages matching patterns, and of
// their dependencies, from the repo root.
func listExports(patterns ...string) (map[string]string, error) {
	args := append([]string{"list", "-export", "-deps", "-f", "{{.ImportPath}}\t{{.Export}}"}, patterns...)
	cmd := exec.Command("go", args...)
	cmd.Dir = ".."
	cmd.Env = os.Environ()
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list -export: %w\n%s", err, stderr.String())
	}
	files := map[string]string{}
	for line := range strings.Lines(string(out)) {
		if p, file, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\t"); file != "" {
			files[p] = file
		}
	}
	return files, nil
}

func openExport(importPath string) (io.ReadCloser, error) {
	files, err := exports()
	if err != nil {
		return nil, err
	}
	file, ok := files[importPath]
	if !ok {
		return nil, fmt.Errorf("no export data for %q", importPath)
	}
	return os.Open(file)
}

var typeCalls = map[string]bool{"TypeText": true, "TypeTextBy": true, "TypePersonTextBy": true, "Paste": true}

var keyCalls = map[string]bool{"SubmitKey": true, "ClearKey": true}

const selfFile = "deliverguard/deliverguard_test.go"

func skipped(p string) bool {
	return strings.HasSuffix(p, "_test.go") || p == selfFile || strings.HasPrefix(p, "testutil/") || strings.Contains(p, "/testutil/")
}

func calleeName(fun ast.Expr) (name string, isSel bool) {
	switch f := fun.(type) {
	case *ast.SelectorExpr:
		return f.Sel.Name, true
	case *ast.Ident:
		return f.Name, false
	}
	return "", false
}

// scan reports the flagged calls in one source file, as a package of one file.
func scan(p, src string) ([]string, error) {
	got, err := scanFiles(map[string]string{p: src})
	return got[p], err
}

// scanFiles parses the files of one package together and returns the flagged
// calls per file path. Skipped paths are not read.
func scanFiles(files map[string]string) (map[string][]string, error) {
	parsed := map[string]*ast.File{}
	var order []string
	for p, src := range files {
		if skipped(p) {
			continue
		}
		f, err := parser.ParseFile(fset, p, src, 0)
		if err != nil {
			return nil, err
		}
		parsed[p] = f
		order = append(order, p)
	}
	sort.Strings(order)
	var candidates []ast.Expr
	for _, p := range order {
		ast.Inspect(parsed[p], func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok && isSendKeys(call) {
				arg := call.Args[0]
				if _, lit := arg.(*ast.BasicLit); !lit && !runtimeArgument(arg) {
					candidates = append(candidates, arg)
				}
			}
			return true
		})
	}
	var info *types.Info
	if len(candidates) > 0 {
		list := make([]*ast.File, 0, len(order))
		for _, p := range order {
			list = append(list, parsed[p])
		}
		info = checkTypes(list, nil)
		for _, arg := range candidates {
			if info.Types[arg].Value == nil {
				// Asked here because checkTypes drops errors: a failed go list
				// would otherwise turn every imported constant into a miss.
				if _, err := exports(); err != nil {
					return nil, err
				}
				info = checkTypes(list, sharedImporter)
				break
			}
		}
	}
	out := map[string][]string{}
	for _, p := range order {
		ast.Inspect(parsed[p], func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			name, isSel := calleeName(call.Fun)
			switch {
			case isSel && typeCalls[name], keyCalls[name]:
				out[p] = append(out[p], name)
			case isSendKeys(call) && sendsSubmit(call.Args[0], info):
				out[p] = append(out[p], `SendKeys("\r")`)
			}
			return true
		})
	}
	return out, nil
}

func isSendKeys(call *ast.CallExpr) bool {
	name, isSel := calleeName(call.Fun)
	return isSel && name == "SendKeys" && len(call.Args) == 1
}

// runtimeArgument recognizes variables, their fields and calls to their
// methods. ParseFile resolves names within a file. Leave unresolved names,
// package selectors, conversions and other expressions to go/types.
func runtimeArgument(arg ast.Expr) bool {
	switch expr := ast.Unparen(arg).(type) {
	case *ast.Ident:
		return expr.Obj != nil && expr.Obj.Kind == ast.Var
	case *ast.SelectorExpr:
		return runtimeArgument(expr.X)
	case *ast.CallExpr:
		fun, ok := ast.Unparen(expr.Fun).(*ast.SelectorExpr)
		return ok && runtimeArgument(fun.X)
	}
	return false
}

func checkTypes(files []*ast.File, imports types.Importer) *types.Info {
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	// Keep any values the checker finds despite unrelated errors.
	conf := types.Config{Importer: imports, Error: func(error) {}}
	_, _ = conf.Check("x", fset, files, info)
	return info
}

func sendsSubmit(arg ast.Expr, info *types.Info) bool {
	if lit, ok := arg.(*ast.BasicLit); ok {
		s, err := strconv.Unquote(lit.Value)
		return lit.Kind == token.STRING && err == nil && s == submitKey
	}
	if info == nil {
		return false
	}
	tv, ok := info.Types[arg]
	return ok && tv.Value != nil && tv.Value.Kind() == constant.String && constant.StringVal(tv.Value) == submitKey
}

func covers(entry, file string) bool {
	if strings.HasSuffix(entry, "/") {
		return strings.HasPrefix(file, entry)
	}
	return entry == file
}

const allowlistHint = " The allowlist is var allowed in deliverguard/deliverguard_test.go. Send text through agentrunner/deliver instead."

// compare returns one problem per unlisted file with a flagged call, per stale
// entry and per entry with an empty reason.
func compare(found map[string][]string, allow map[string]string) []string {
	var problems []string
	for file, calls := range found {
		listed := false
		for e := range allow {
			listed = listed || covers(e, file)
		}
		if !listed {
			problems = append(problems, fmt.Sprintf("%s: calls %s outside the allowlist."+allowlistHint, file, strings.Join(calls, ", ")))
		}
	}
	for e, reason := range allow {
		if strings.TrimSpace(reason) == "" {
			problems = append(problems, fmt.Sprintf("%s: allowlist entry has no reason."+allowlistHint, e))
		}
		used := false
		for file := range found {
			used = used || covers(e, file)
		}
		if !used {
			problems = append(problems, fmt.Sprintf("%s: stale allowlist entry holds no flagged call; drop it."+allowlistHint, e))
		}
	}
	sort.Strings(problems)
	return problems
}

func scanTree(t *testing.T) map[string][]string {
	t.Helper()
	byDir := map[string]map[string]string{}
	for _, p := range repofiles.List(t, "*.go") {
		if skipped(p) {
			continue
		}
		src, err := os.ReadFile(filepath.Join("..", p))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		dir := path.Dir(p)
		if byDir[dir] == nil {
			byDir[dir] = map[string]string{}
		}
		byDir[dir][p] = string(src)
	}
	found := map[string][]string{}
	for _, files := range byDir {
		got, err := scanFiles(files)
		if err != nil {
			t.Fatal(err)
		}
		maps.Copy(found, got)
	}
	return found
}

func TestNoTypingOutsideDeliver(t *testing.T) {
	for _, p := range compare(scanTree(t), allowed) {
		t.Error(p)
	}
}

func TestScan(t *testing.T) {
	cases := []struct {
		name, body, decl string
		want             int
	}{
		{"TypeText", `h.TypeText("x")`, "", 1},
		{"TypeTextBy", `h.TypeTextBy("x", 1)`, "", 1},
		{"TypePersonTextBy", `h.TypePersonTextBy("x")`, "", 1},
		{"Paste", `h.Paste("x")`, "", 1},
		{"SubmitKey", `_ = t.SubmitKey(true)`, "", 1},
		{"ClearKey", `_ = t.ClearKey()`, "", 1},
		{"SendKeys literal CR", `h.SendKeys("\r")`, "", 1},
		{"SendKeys named constant", `h.SendKeys(submit)`, `const submit = "\r"`, 1},
		{"SendKeys escape", `h.SendKeys("\x1b")`, "", 0},
		{"SendKeys letter", `h.SendKeys("i")`, "", 0},
		{"SendKeys variable", `key := "\r"; h.SendKeys(key)`, "", 0},
		{"SendKeys field", `h.SendKeys(holder.key)`, "", 0},
		{"SendKeys method result", `h.SendKeys(holder.key())`, "", 0},
		{"SendKeys other constant", `h.SendKeys(esc)`, `const esc = "\x1b"`, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := "package x\n" + c.decl + "\nfunc f(h, t, holder any) {\n\t" + c.body + "\n}\n"
			got, err := scan("x/x.go", src)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != c.want {
				t.Fatalf("found %v, want %d", got, c.want)
			}
		})
	}
}

// Large: a constant folded from an import could be missed, which needs the real type loader across packages.
func TestScan_ImportedConstant(t *testing.T) {
	got, err := scanFiles(map[string]string{
		"x/a.go": "package x\nimport \"strconv\"\nconst submit = string(rune(13 + strconv.IntSize%8))\n",
		"x/b.go": "package x\nfunc f(h any) { h.SendKeys(submit) }\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got["x/b.go"]) != 1 {
		t.Fatalf("found %v, want one call in x/b.go", got)
	}
}

func TestScan_ConstantInAnotherFile(t *testing.T) {
	got, err := scanFiles(map[string]string{
		"x/a.go": "package x\nconst submit = \"\\r\"\n",
		"x/b.go": "package x\nfunc f(h any) { h.SendKeys(submit) }\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got["x/b.go"]) != 1 {
		t.Fatalf("found %v, want one call in x/b.go", got)
	}
}

func TestScan_ConstantInAnImportedPackage(t *testing.T) {
	got, err := scanFiles(map[string]string{
		"x/a.go": "package x\nimport \"github.com/elentok/gx/deliverguard/testdata/keys\"\nfunc f(h any) { h.SendKeys(keys.Submit) }\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got["x/a.go"]) != 1 {
		t.Fatalf("found %v, want one call in x/a.go", got)
	}
}

func TestListExports_FailureCarriesStderr(t *testing.T) {
	_, err := listExports("./deliverguard/testdata/missing")
	if err == nil || !strings.Contains(err.Error(), "directory not found") {
		t.Fatalf("got %v, want the go list stderr", err)
	}
}

func TestScan_GoListFailureFailsTheScan(t *testing.T) {
	old := exports
	t.Cleanup(func() { exports = old })
	broken := errors.New("go list broke")
	exports = func() (map[string]string, error) { return nil, broken }

	_, err := scan("x/x.go", "package x\nimport \"github.com/elentok/gx/deliverguard/testdata/keys\"\nfunc f(h any) { h.SendKeys(keys.Submit) }\n")
	if !errors.Is(err, broken) {
		t.Fatalf("got %v, want the go list error", err)
	}
}

func TestScan_SkipsTestsAndTestutil(t *testing.T) {
	for _, p := range []string{"x/x_test.go", "testutil/agentfake/harness.go"} {
		got, err := scan(p, "package x\nfunc f(h any) { h.Paste(1) }\n")
		if err != nil || len(got) != 0 {
			t.Errorf("%s: got %v, %v; want skipped", p, got, err)
		}
	}
}

func TestCompare(t *testing.T) {
	found := map[string][]string{"a/b.go": {"Paste"}}
	cases := []struct {
		name  string
		found map[string][]string
		allow map[string]string
		want  string // empty means no problem
	}{
		{"listed file", found, map[string]string{"a/b.go": "r"}, ""},
		{"listed dir", found, map[string]string{"a/": "r"}, ""},
		{"unlisted", found, map[string]string{"c/": "r"}, "a/b.go: calls Paste outside the allowlist"},
		{"stale", found, map[string]string{"a/": "r", "c/": "r"}, "c/: stale"},
		{"empty reason", found, map[string]string{"a/": " "}, "a/: allowlist entry has no reason"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := strings.Join(compare(c.found, c.allow), "\n")
			if c.want == "" {
				if got != "" {
					t.Fatalf("unexpected problems: %s", got)
				}
				return
			}
			if !strings.Contains(got, c.want) || !strings.Contains(got, "var allowed in deliverguard/deliverguard_test.go") {
				t.Fatalf("problems %q do not contain %q and the hint", got, c.want)
			}
		})
	}
}
