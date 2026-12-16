// Package sizeguard holds the repo-wide size guardrail (docs/specs/split-server-pkg.md,
// "Guardrail"). It fails when a package, a file or a type grows past its limit, so a
// large unit is split instead of growing further.
package sizeguard

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	gxcheck "github.com/elentok/gx/check"
	"github.com/elentok/gx/testutil/repofiles"
)

// Default limits.
const (
	maxPackageFiles   = 50
	maxSourceLines    = 4500
	maxTestLines      = 5000
	maxTestFuncs      = 180
	maxFileLines      = 1000
	maxMethodsPerType = 50
)

// Measures, as they appear in messages and in package exception keys.
const (
	measureFiles       = "files"
	measureSourceLines = "source lines"
	measureTestLines   = "test lines"
	measureTestFuncs   = "Test funcs"
	measureLines       = "lines"
	measureMethods     = "methods"
)

// Reasons are the only reasons an exception entry may give.
const (
	reasonGenerated = "generated"
	reasonCohesive  = "cohesive type"
	reasonTableData = "table data"
	// countNote says how sizes are counted; the headroom is the limit minus the size, so "over by K" is the least a fix must free.
	countNote        = "Every line counts, blank and comment lines included. Headroom is the limit minus the size, so a fix must free at least the over-by amount."
	splitInstruction = "Split it, do not raise the limit. See .ai/index.md (File size)."
	packageTail      = "Do not raise the limit. See .ai/index.md (File size)."
)

// packageInstructions say, per package measure, what counts and the fix that can lower it.
// Each directory is its own total: subdirectories never count.
var packageInstructions = map[string]string{
	measureFiles:       "Source and test Go files directly in the directory count; subdirectories do not. Merge files (each within the per-file limit) or move code to another package; splitting a file raises this count.",
	measureSourceLines: "Only non-test Go files directly in the directory count; test files and subdirectories do not. Move non-test code to another package (a subdirectory is one) or delete code; splitting a file cannot lower it.",
	measureTestLines:   "Only Go test files directly in the directory count; source files and subdirectories do not. Trim tests, or move tests with the code they cover to another package; splitting a file cannot lower it.",
	measureTestFuncs:   "Only Test funcs of test files directly in the directory count; subdirectories do not. Merge tests into table tests, delete tests, or move them with the code they cover; splitting a file cannot lower it.",
}

// instructionFor returns the fix that can actually lower the measure.
func instructionFor(measure string) string {
	if s, ok := packageInstructions[measure]; ok {
		return s + " " + packageTail
	}
	return splitInstruction
}

var reasons = []string{reasonGenerated, reasonCohesive, reasonTableData}

// exception raises one limit. Entries only shrink: the limit must equal the current
// size, and the entry goes once the size is back under the default.
//
// Keys: a file path ("server/x.go"), a type ("server.Type", directory then name) or a
// package measure ("server:files", "server:source lines", "server:test lines",
// "server:Test funcs").
type exception struct {
	limit  int
	reason string
}

// exceptions starts empty and stays empty unless a split proves infeasible.
var exceptions = map[string]exception{}

type measurement struct {
	key, name, measure string
	size, def          int
	parts              []filePart // per-file contribution, package measures only
}

type filePart struct {
	path string
	n    int
}

// maxBreakdownFiles caps the files named on a package breach line. The line stays one
// line, because gx check keeps only the first line of a guard message.
const maxBreakdownFiles = 5

// breakdown names the files contributing most to the measure, largest first, as
// base name and count.
func breakdown(parts []filePart) string {
	parts = slices.Clone(parts)
	sort.SliceStable(parts, func(i, j int) bool { return parts[i].n > parts[j].n })
	if len(parts) > maxBreakdownFiles {
		parts = parts[:maxBreakdownFiles]
	}
	items := make([]string, len(parts))
	for i, p := range parts {
		items[i] = fmt.Sprintf("%s %d", path.Base(p.path), p.n)
	}
	return " Largest: " + strings.Join(items, ", ") + "."
}

func countLines(src string) int {
	n := strings.Count(src, "\n")
	if src != "" && !strings.HasSuffix(src, "\n") {
		n++
	}
	return n
}

func isTestFunc(fn *ast.FuncDecl) bool {
	if fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") || fn.Type.Params == nil {
		return false
	}
	if len(fn.Type.Params.List) != 1 {
		return false
	}
	star, ok := fn.Type.Params.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "T" {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "testing"
}

// receiverName unwraps pointer, paren and generic receivers to the type name.
func receiverName(e ast.Expr) string {
	for {
		switch x := e.(type) {
		case *ast.StarExpr:
			e = x.X
		case *ast.ParenExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.IndexListExpr:
			e = x.X
		case *ast.Ident:
			return x.Name
		default:
			return ""
		}
	}
}

type pkgStats struct {
	files, sourceLines, testLines, testFuncs int
	parts                                    map[string][]filePart // measure -> per-file counts
}

func (s *pkgStats) addPart(measure, p string, n int) {
	if n > 0 {
		s.parts[measure] = append(s.parts[measure], filePart{p, n})
	}
}

// measure sizes every package, file and type in files (tracked path -> source).
func measure(files map[string]string) ([]measurement, []string) {
	var problems []string
	pkgs := map[string]*pkgStats{}
	methods := map[string]int{}
	var out []measurement

	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	for _, p := range paths {
		src := files[p]
		dir := path.Dir(p)
		isTest := strings.HasSuffix(p, "_test.go")
		lines := countLines(src)
		st := pkgs[dir]
		if st == nil {
			st = &pkgStats{parts: map[string][]filePart{}}
			pkgs[dir] = st
		}
		st.files++
		st.addPart(measureFiles, p, lines)
		if isTest {
			st.testLines += lines
			st.addPart(measureTestLines, p, lines)
		} else {
			st.sourceLines += lines
			st.addPart(measureSourceLines, p, lines)
		}
		out = append(out, measurement{p, p, measureLines, lines, maxFileLines, nil})

		f, err := parser.ParseFile(token.NewFileSet(), p, src, parser.SkipObjectResolution)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: cannot parse: %v", p, err))
			continue
		}
		fileTestFuncs := 0
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			switch {
			case isTest && isTestFunc(fn):
				st.testFuncs++
				fileTestFuncs++
			case !isTest && fn.Recv != nil && len(fn.Recv.List) == 1:
				if name := receiverName(fn.Recv.List[0].Type); name != "" {
					methods[dir+"."+name]++
				}
			}
		}
		st.addPart(measureTestFuncs, p, fileTestFuncs)
	}

	for dir, st := range pkgs {
		for _, m := range []struct {
			measure   string
			size, def int
		}{
			{measureFiles, st.files, maxPackageFiles},
			{measureSourceLines, st.sourceLines, maxSourceLines},
			{measureTestLines, st.testLines, maxTestLines},
			{measureTestFuncs, st.testFuncs, maxTestFuncs},
		} {
			out = append(out, measurement{dir + ":" + m.measure, dir, m.measure, m.size, m.def, st.parts[m.measure]})
		}
	}
	for key, n := range methods {
		out = append(out, measurement{key, key, measureMethods, n, maxMethodsPerType, nil})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].key+out[i].measure < out[j].key+out[j].measure })
	return out, problems
}

// exceptionsHint tells an agent which file holds the allowlist.
const exceptionsHint = " The allowlist is var exceptions in sizeguard/sizeguard_test.go."

// check returns one problem per breach or bad exception entry.
func check(files map[string]string, allow map[string]exception) []string {
	ms, problems := measure(files)
	seen := map[string]bool{}
	for _, m := range ms {
		seen[m.key] = true
		limit := m.def
		if e, ok := allow[m.key]; ok {
			switch {
			case m.size <= m.def:
				problems = append(problems, fmt.Sprintf("%s: exception entry is not needed (%s is %d, default limit is %d): drop the entry."+exceptionsHint, m.key, m.measure, m.size, m.def))
				continue
			case e.limit > m.size:
				problems = append(problems, fmt.Sprintf("%s: exception limit %d is above the current %s %d: lower the limit."+exceptionsHint, m.key, e.limit, m.measure, m.size))
				continue
			}
			limit = e.limit
		}
		if m.size > limit {
			msg := fmt.Sprintf("%s: %s %d, limit %d, over by %d (headroom %d). %s %s", m.name, m.measure, m.size, limit, m.size-limit, limit-m.size, countNote, instructionFor(m.measure))
			if m.measure != measureFiles && len(m.parts) > 0 {
				msg += breakdown(m.parts)
			}
			problems = append(problems, msg)
		}
	}
	keys := make([]string, 0, len(allow))
	for k := range allow {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !seen[k] {
			problems = append(problems, fmt.Sprintf("%s: exception entry matches nothing: drop the entry."+exceptionsHint, k))
		}
		if !slices.Contains(reasons, allow[k].reason) {
			problems = append(problems, fmt.Sprintf("%s: exception reason %q is not one of %v.", k, allow[k].reason, reasons))
		}
	}
	return problems
}

// packageHeadroom is one package measure with its distance from the limit in force.
type packageHeadroom struct {
	name, measure       string
	size, limit, margin int
}

func (h packageHeadroom) String() string {
	return fmt.Sprintf("%s: %s %d, limit %d, headroom %d", h.name, h.measure, h.size, h.limit, h.margin)
}

// tightest returns the n package measures closest to their limit, smallest headroom first.
// A valid exception entry replaces the default limit, as in check.
func tightest(files map[string]string, allow map[string]exception, n int) []packageHeadroom {
	ms, _ := measure(files)
	var out []packageHeadroom
	for _, m := range ms {
		if m.key == m.name { // file and type measures are not package totals
			continue
		}
		limit := m.def
		if e, ok := allow[m.key]; ok && e.limit >= m.size {
			limit = e.limit
		}
		out = append(out, packageHeadroom{m.name, m.measure, m.size, limit, limit - m.size})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].margin < out[j].margin })
	return out[:min(n, len(out))]
}

func trackedSources(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, p := range repofiles.List(t, "*.go") {
		src, err := os.ReadFile(filepath.Join("..", p))
		if err != nil {
			continue // listed but deleted in the working tree
		}
		files[p] = string(src)
	}
	return files
}

func TestSizeLimits(t *testing.T) {
	files := trackedSources(t)
	for _, p := range check(files, exceptions) {
		t.Error(p)
	}
	if t.Failed() {
		return // headroom lines would bury the breaches
	}
	for _, h := range tightest(files, exceptions, 10) {
		t.Log(h)
	}
}

// The claim lint warns from the declared limits, so they must stay these ones.
func TestDeclaredLimitsMatch(t *testing.T) {
	limits, err := gxcheck.SizeLimitsAt("..")
	if err != nil {
		t.Fatal(err)
	}
	if limits == nil {
		t.Fatalf("%s declares no size-limits", gxcheck.MainConfigPath)
	}
	goFiles, testFiles := []string{"**/*.go"}, []string{"**/*_test.go"}
	want := []gxcheck.SizeRule{
		{Per: gxcheck.SizePerFile, Files: goFiles, MaxLines: maxFileLines},
		{Per: gxcheck.SizePerDir, Files: goFiles, Exclude: testFiles, MaxLines: maxSourceLines},
		{Per: gxcheck.SizePerDir, Files: testFiles, MaxLines: maxTestLines},
	}
	if !reflect.DeepEqual(limits.Rules, want) {
		t.Errorf("declared rules = %+v, want %+v", limits.Rules, want)
	}
}

func TestExceptionReasons(t *testing.T) {
	for k, e := range exceptions {
		if !slices.Contains(reasons, e.reason) {
			t.Errorf("%s: reason %q is not one of %v", k, e.reason, reasons)
		}
	}
}

// fixtures

func src(pkg string, lines int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\n", pkg)
	for range lines - 1 {
		b.WriteString("// filler\n")
	}
	return b.String()
}

func tests(pkg string, n int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "package %s\nimport \"testing\"\n", pkg)
	for i := range n {
		fmt.Fprintf(&b, "func Test%d(t *testing.T) {}\n", i)
	}
	return b.String()
}

func methodsOf(recv string, n int) string {
	var b strings.Builder
	b.WriteString("package x\ntype T struct{}\n")
	for i := range n {
		fmt.Fprintf(&b, "func (%s) M%d() {}\n", recv, i)
	}
	return b.String()
}

func many(dir string, n, lines int, suffix string) map[string]string {
	files := map[string]string{}
	for i := range n {
		files[fmt.Sprintf("%s/f%d%s", dir, i, suffix)] = src("x", lines)
	}
	return files
}

func merge(parts ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, m := range parts {
		maps.Copy(out, m)
	}
	return out
}

func TestCheck_TightestOrdersByHeadroom(t *testing.T) {
	var parts []map[string]string
	for i := 1; i <= 12; i++ {
		parts = append(parts, many(fmt.Sprintf("p%02d", i), i, 1, ".go"))
	}
	got := tightest(merge(parts...), nil, 10)
	if len(got) != 10 {
		t.Fatalf("got %d entries, want 10", len(got))
	}
	for i, h := range got {
		n := 12 - i
		want := packageHeadroom{fmt.Sprintf("p%02d", n), measureFiles, n, maxPackageFiles, maxPackageFiles - n}
		if h != want {
			t.Errorf("entry %d = %v, want %v", i, h, want)
		}
	}
}

func TestCheck_TightestUsesExceptionLimit(t *testing.T) {
	files := many("big", 60, 1, ".go")
	allow := map[string]exception{"big:files": {limit: 70, reason: reasonCohesive}}
	got := tightest(files, allow, 1)
	if len(got) != 1 || got[0].limit != 70 || got[0].margin != 10 {
		t.Errorf("got %v, want files limit 70 headroom 10", got)
	}
}

func TestCheck_BreachMessageCarriesHeadroom(t *testing.T) {
	got := check(many("big", 53, 1, ".go"), nil)
	if len(got) != 1 || !strings.Contains(got[0], "over by 3 (headroom -3)") {
		t.Errorf("got %v, want over by 3 (headroom -3)", got)
	}
}

func TestCheck_Breaches(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  []string // every substring must appear in one message
	}{
		{"too many files", many("big", 51, 1, ".go"), []string{"big: files 51, limit 50, over by 1", "move code to another package", "subdirectories do not", "splitting a file raises this count", "blank and comment lines included", "Headroom is the limit minus the size"}},
		{"too many source lines", many("big", 6, 751, ".go"), []string{"big: source lines 4506, limit 4500, over by 6", "Move non-test code to another package", "test files and subdirectories do not", "splitting a file cannot lower it"}},
		{"too many test lines", many("big", 6, 834, "_test.go"), []string{"big: test lines 5004, limit 5000, over by 4", "Only Go test files", "subdirectories do not", "splitting a file cannot lower it"}},
		{"too many Test funcs", map[string]string{"big/a_test.go": tests("x", 181)}, []string{"big: Test funcs 181, limit 180, over by 1", "table tests", "subdirectories do not", "splitting a file cannot lower it"}},
		{"file too long", map[string]string{"p/long.go": src("x", 1001)}, []string{"p/long.go: lines 1001, limit 1000, over by 1", "Split it"}},
		{"test file too long", map[string]string{"p/long_test.go": src("x", 1001)}, []string{"p/long_test.go: lines 1001, limit 1000", "Split it"}},
		{"type too many methods", map[string]string{"p/t.go": methodsOf("t *T", 51)}, []string{"p.T: methods 51, limit 50, over by 1", "Split it"}},
		{"value receiver", map[string]string{"p/t.go": methodsOf("t T", 51)}, []string{"p.T: methods 51"}},
		{"generic receiver", map[string]string{"p/t.go": strings.Replace(methodsOf("t *T[K]", 51), "type T struct{}", "type T[K any] struct{}", 1)}, []string{"p.T: methods 51"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			problems := check(c.files, nil)
			if len(problems) == 0 {
				t.Fatal("want a problem, got none")
			}
			for _, w := range append(c.want, "not raise the limit", ".ai/index.md") {
				if !slices.ContainsFunc(problems, func(p string) bool { return strings.Contains(p, w) }) {
					t.Errorf("no problem contains %q:\n%s", w, strings.Join(problems, "\n"))
				}
			}
		})
	}
}

func TestCheck_PackageBreachListsLargestFiles(t *testing.T) {
	files := map[string]string{
		"big/small_test.go": src("x", 10),
		"big/huge_test.go":  src("x", 600),
	}
	for i := range 10 {
		files[fmt.Sprintf("big/f%d_test.go", i)] = src("x", 490)
	}
	problems := check(files, nil)
	if len(problems) != 1 {
		t.Fatalf("want one problem, got:\n%s", strings.Join(problems, "\n"))
	}
	got := problems[0]
	if strings.Contains(got, "\n") || len(got) >= 750 {
		t.Errorf("want one line under 750 chars, got %d:\n%s", len(got), got)
	}
	if !strings.Contains(got, "over by 510") || !strings.Contains(got, "Largest: huge_test.go 600, f0_test.go 490, f1_test.go 490, f2_test.go 490, f3_test.go 490.") {
		t.Errorf("want the 5 largest files by base name on the first line:\n%s", got)
	}
}

func TestCheck_SourceLinesBreachListsOnlyCountingFiles(t *testing.T) {
	files := many("big", 6, 751, ".go")
	files["big/huge_test.go"] = src("x", 900)
	files["big/sub/deep.go"] = src("x", 950)
	got := check(files, nil)
	var msg string
	for _, p := range got {
		if strings.HasPrefix(p, "big: source lines") {
			msg = p
		}
	}
	if msg == "" || strings.Contains(msg, "huge_test.go") || strings.Contains(msg, "deep.go") || strings.Contains(msg, "Trim tests") {
		t.Errorf("want a source-lines breach naming no test or subdirectory file:\n%s", strings.Join(got, "\n"))
	}
}

func TestCheck_FilesBreachListsNoFiles(t *testing.T) {
	got := check(many("big", 51, 1, ".go"), nil)
	if len(got) != 1 || strings.Contains(got[0], "Largest") {
		t.Errorf("want a files breach without a file list, got %v", got)
	}
}

func TestCheck_TestFuncsBreachNamesFilesWithCounts(t *testing.T) {
	problems := check(map[string]string{
		"big/a_test.go": tests("x", 40),
		"big/b_test.go": tests("x", 100),
		"big/c_test.go": tests("x", 41),
	}, nil)
	if len(problems) != 1 {
		t.Fatalf("want one problem, got:\n%s", strings.Join(problems, "\n"))
	}
	got := problems[0]
	order := []string{"b_test.go 100", "c_test.go 41", "a_test.go 40"}
	last := -1
	for _, w := range order {
		i := strings.Index(got, w)
		if i < 0 || i < last {
			t.Fatalf("want %q after the previous row, largest first:\n%s", w, got)
		}
		last = i
	}
}

func TestCheck_WithinLimits(t *testing.T) {
	files := merge(
		many("a", 50, 1, ".go"),
		map[string]string{
			"b/a_test.go": tests("x", 180) + "func TestNot(t *testing.B) {}\nfunc Test(x int) {}\nfunc BenchmarkX(b *testing.B) {}\nfunc ExampleX() {}\n",
			"b/long.go":   src("x", 1000),
			"c/t.go":      methodsOf("t *T", 50),
			"c/t_test.go": "package x\nfunc (T) A() {}\nfunc (T) B() {}\n", // test-file methods do not count
			"d/m.go":      "package main\nfunc main() {}\n",
		},
	)
	if problems := check(files, nil); len(problems) != 0 {
		t.Fatalf("want none, got:\n%s", strings.Join(problems, "\n"))
	}
}

func TestCheck_Exceptions(t *testing.T) {
	over := map[string]string{"p/long.go": src("x", 1200)}
	cases := []struct {
		name  string
		files map[string]string
		allow map[string]exception
		want  []string // empty: no problems
	}{
		{"entry matching the size passes", over, map[string]exception{"p/long.go": {1200, reasonCohesive}}, nil},
		{"entry above the current size", over, map[string]exception{"p/long.go": {1300, reasonCohesive}}, []string{"p/long.go", "lower the limit", "1300", "1200", "sizeguard/sizeguard_test.go"}},
		{"entry under the default", map[string]string{"p/short.go": src("x", 10)}, map[string]exception{"p/short.go": {1100, reasonCohesive}}, []string{"p/short.go", "drop the entry", "10", "1000", "sizeguard/sizeguard_test.go"}},
		{"entry for nothing", over, map[string]exception{"gone/x.go": {1100, reasonCohesive}}, []string{"gone/x.go", "drop the entry", "sizeguard/sizeguard_test.go"}},
		{"unknown reason", over, map[string]exception{"p/long.go": {1200, "because"}}, []string{"p/long.go", "reason"}},
		{"entry below the size still fails", over, map[string]exception{"p/long.go": {1100, reasonCohesive}}, []string{"p/long.go", "lines 1200, limit 1100, over by 100", "Split"}},
		{"package entry", many("big", 51, 1, ".go"), map[string]exception{"big:files": {51, reasonGenerated}}, nil},
		{"type entry", map[string]string{"p/t.go": methodsOf("t *T", 60)}, map[string]exception{"p.T": {60, reasonCohesive}}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			problems := check(c.files, c.allow)
			if len(c.want) == 0 {
				if len(problems) != 0 {
					t.Fatalf("want none, got:\n%s", strings.Join(problems, "\n"))
				}
				return
			}
			joined := strings.Join(problems, "\n")
			for _, w := range c.want {
				if !strings.Contains(joined, w) {
					t.Errorf("no problem contains %q:\n%s", w, joined)
				}
			}
		})
	}
}

func TestCheck_OneErrorPerProblem(t *testing.T) {
	files := merge(many("big", 51, 1, ".go"), map[string]string{"p/long.go": src("x", 1001)})
	if got := len(check(files, nil)); got != 2 {
		t.Fatalf("want 2 problems, got %d", got)
	}
}
