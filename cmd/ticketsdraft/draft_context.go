package ticketsdraft

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/claimlint"
	"github.com/elentok/gx/tickets/renderdata"
	"github.com/elentok/gx/tickets/ticketspec"
)

const (
	// maxRangeLines, maxTypeLines and maxHelpers keep one digest small: a
	// writer reads what the pack lacks, so the pack never repeats a file.
	maxRangeLines = 80
	maxTypeLines  = 30
	maxHelpers    = 8
	maxTextHits   = 5
)

var (
	pointerRangeRe = regexp.MustCompile(`^(\d+)(?:-(\d+))?$`)
	// Not a helper: the entry points a test runner calls.
	testEntryRe = regexp.MustCompile(`^(Test|Benchmark|Fuzz|Example)`)
)

func newContextCmd(d Deps) *cobra.Command {
	var pointersPath, manifestFlag string
	var noLSP bool
	c := &cobra.Command{
		Use:   "context <project:epic> --pointers <file> [--manifest <manifest.yaml>] [<slug>...]",
		Short: "print a code digest for each drafted ticket from its pointers",
		Long: `Print, for each ticket of the pointers file, the signatures of its named
symbols, their callers, the package's tests and test helpers, and file sizes.
A file two tickets share is digested once. Pointers that could not be resolved
end each ticket's digest under "Not read:".

The pointers file has one block per ticket: a "<slug>:" line, then one pointer
per line, indented. A pointer is "path", "path:Symbol" (or "path:Type.Method")
or "path:12-40". Blank lines and lines that start with # are ignored. Slug
arguments print only those tickets.`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if pointersPath == "" {
				return fmt.Errorf("context needs --pointers <file>")
			}
			cwd, err := d.Getwd()
			if err != nil {
				return err
			}
			manifest, project, design, err := d.draftManifest(cwd, args[0], manifestFlag)
			if err != nil {
				return err
			}
			o := contextOptions{
				Cwd: cwd, Manifest: manifest, Pointers: pointersPath, Slugs: args[1:], NoLSP: noLSP,
				Epic: logEpic(project, design, args[0]),
			}
			return d.runContext(o, c.OutOrStdout())
		},
	}
	c.Flags().StringVar(&pointersPath, "pointers", "", "the pointers file: one `<slug>:` block per ticket")
	c.Flags().StringVar(&manifestFlag, "manifest", "", "the manifest `draft` wrote; only for an epic with no Design")
	c.Flags().BoolVar(&noLSP, "no-lsp", false, "find callers and usages with rg only, never a language server")
	return c
}

// ticketPointers is the pointers of one ticket.
type ticketPointers struct {
	Slug     string
	Pointers []string
}

// parsePointers reads the pointers file. The order of the file is the order of
// the digest.
func parsePointers(data []byte) ([]ticketPointers, error) {
	var out []ticketPointers
	sc := bufio.NewScanner(bytes.NewReader(data))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case strings.HasSuffix(line, ":") && !strings.HasPrefix(sc.Text(), " ") && !strings.HasPrefix(sc.Text(), "\t"):
			out = append(out, ticketPointers{Slug: strings.TrimSuffix(line, ":")})
		case len(out) == 0:
			return nil, fmt.Errorf("pointers line %d: %q comes before any `<slug>:` line", n, line)
		default:
			line = strings.TrimSpace(strings.TrimPrefix(line, "- "))
			last := &out[len(out)-1]
			last.Pointers = append(last.Pointers, strings.Trim(line, "`"))
		}
	}
	return out, sc.Err()
}

// pointer is one parsed pointer: a file, plus a symbol or a line range.
type pointer struct {
	File, Symbol string
	From, To     int
}

func parsePointer(s string) pointer {
	file, tail, ok := strings.Cut(s, ":")
	if !ok || tail == "" {
		return pointer{File: s}
	}
	if m := pointerRangeRe.FindStringSubmatch(tail); m != nil {
		from, _ := strconv.Atoi(m[1])
		to := from
		if m[2] != "" {
			to, _ = strconv.Atoi(m[2])
		}
		return pointer{File: file, From: from, To: to}
	}
	return pointer{File: file, Symbol: tail}
}

// runContext prints the digest of every ticket in the pointers file, limited to
// slugs when given. A slug the draft does not know is an error: a writer that
// reads another ticket's pack by mistake would work from the wrong code.
// contextOptions is everything one `draft context` run needs besides its
// output writer. Epic is the address its language-server calls are logged
// under.
type contextOptions struct {
	Cwd, Manifest, Pointers, Epic string
	Slugs                         []string
	NoLSP                         bool
}

func (d Deps) runContext(o contextOptions, w io.Writer) error {
	cwd, manifest, pointersPath, slugs, noLSP := o.Cwd, o.Manifest, o.Pointers, o.Slugs, o.NoLSP
	data, err := os.ReadFile(pointersPath)
	if err != nil {
		return err
	}
	blocks, err := parsePointers(data)
	if err != nil {
		return err
	}
	render, err := renderdata.Read(manifest)
	if err != nil {
		return fmt.Errorf("no draft for this epic; run `gx tickets draft` first: %w", err)
	}
	for _, b := range blocks {
		if _, ok := render.Ticket(b.Slug); !ok {
			return fmt.Errorf("pointers name %q, which is not a drafted ticket", b.Slug)
		}
	}
	for _, s := range slugs {
		if !slices.ContainsFunc(blocks, func(b ticketPointers) bool { return b.Slug == s }) {
			return fmt.Errorf("the pointers file has no block for %q", s)
		}
	}
	co, err := claimlint.CheckoutAt(cwd)
	if err != nil {
		return err
	}
	pack := &contextPack{
		root: co.Root, w: w,
		finder: newContextFinder(co.Root, co.Commit, d.Env.Env, noLSP),
		seen:   map[string]string{},
	}
	pack.finder.epic = o.Epic
	_, pack.rgOK = lookRg()
	pack.ts = newTSServers(pack.finder, noLSP)
	defer pack.ts.Close()
	pack.py = newLSPServers(pyLang, pack.finder, noLSP)
	defer pack.py.Close()
	fmt.Fprintf(w, "context pack at %s\n", co.Commit)
	for _, b := range blocks {
		if len(slugs) == 0 || slices.Contains(slugs, b.Slug) {
			pack.ticket(b)
		}
	}
	if note := pack.finder.goplsNote(); note != "" {
		fmt.Fprintf(w, "note: %s\n", note)
	}
	for _, s := range []*lspServers{pack.ts, pack.py} {
		if note := s.note(); note != "" {
			fmt.Fprintf(w, "note: %s\n", note)
		}
	}
	return nil
}

func lookRg() (string, bool) {
	p, err := exec.LookPath("rg")
	return p, err == nil
}

// contextPack builds the digests of one run. seen maps a digest key (a pointer
// or a package directory) to the ticket that printed it first.
type contextPack struct {
	root   string
	w      io.Writer
	finder *callerFinder
	rgOK   bool
	ts, py *lspServers
	seen   map[string]string
	// headed is the files whose size line the current ticket printed.
	headed map[string]bool
}

func (p *contextPack) ticket(b ticketPointers) {
	fmt.Fprintf(p.w, "\n## %s\n", b.Slug)
	var notRead []string
	dirs := map[string][]string{}
	p.headed = map[string]bool{}
	for _, raw := range b.Pointers {
		ptr := parsePointer(raw)
		if first, ok := p.seen[raw]; ok {
			fmt.Fprintf(p.w, "- %s: same as ticket %s above\n", raw, first)
			p.addDir(dirs, ptr.File)
			continue
		}
		p.seen[raw] = b.Slug
		if reason := p.pointer(ptr, raw); reason != "" {
			notRead = append(notRead, raw+": "+reason)
			continue
		}
		p.addDir(dirs, ptr.File)
	}
	for _, key := range slices.Sorted(maps.Keys(dirs)) {
		p.packageDigest(b.Slug, key, dirs[key])
	}
	if len(notRead) == 0 {
		fmt.Fprintln(p.w, "Not read: none")
		return
	}
	fmt.Fprintln(p.w, "Not read:")
	for _, n := range notRead {
		fmt.Fprintf(p.w, "- %s\n", n)
	}
}

func (p *contextPack) addDir(dirs map[string][]string, file string) {
	var kind string
	switch {
	case isTS(file):
		kind = "ts"
	case isPy(file):
		kind = "py"
	case strings.HasSuffix(file, ".go"):
		kind = "go"
	default:
		return
	}
	if _, err := os.Stat(filepath.Join(p.root, file)); err == nil {
		key := kind + ":" + filepath.Dir(file)
		if !slices.Contains(dirs[key], file) {
			dirs[key] = append(dirs[key], file)
		}
	}
}

// pointer prints the digest of one pointer and returns why it could not, or "".
func (p *contextPack) pointer(ptr pointer, raw string) string {
	if filepath.IsAbs(ptr.File) || strings.Contains(ptr.File, "..") {
		return "path leaves the checkout"
	}
	path := filepath.Join(p.root, ptr.File)
	data, err := os.ReadFile(path)
	if err != nil {
		return "no such file"
	}
	lines := bytes.Count(data, []byte("\n"))
	if len(data) > 0 && data[len(data)-1] != '\n' {
		lines++
	}
	if !p.headed[ptr.File] {
		p.headed[ptr.File] = true
		fmt.Fprintf(p.w, "- %s: %d lines, %d bytes\n", ptr.File, lines, len(data))
	}
	switch {
	case ptr.Symbol != "":
		return p.symbol(ptr, data)
	case ptr.From > 0:
		return p.lineRange(ptr, data, lines)
	}
	return ""
}

func (p *contextPack) lineRange(ptr pointer, data []byte, total int) string {
	if ptr.From > total || ptr.To < ptr.From {
		return fmt.Sprintf("range %d-%d is outside the file (%d lines)", ptr.From, ptr.To, total)
	}
	src := strings.Split(string(data), "\n")
	to := min(ptr.To, total)
	shown := min(to, ptr.From+maxRangeLines-1)
	for i := ptr.From; i <= shown; i++ {
		fmt.Fprintf(p.w, "    %d| %s\n", i, src[i-1])
	}
	if shown < to {
		fmt.Fprintf(p.w, "    ... %d more lines, read %s:%d-%d\n", to-shown, ptr.File, shown+1, to)
	}
	return ""
}

func (p *contextPack) symbol(ptr pointer, data []byte) string {
	switch {
	case isTS(ptr.File):
		return p.lspSymbol(ptr, data, p.ts, tsDeclHead)
	case isPy(ptr.File):
		return p.lspSymbol(ptr, data, p.py, pyDeclHead)
	}
	if !strings.HasSuffix(ptr.File, ".go") {
		return p.textSymbol(ptr)
	}
	line, text, ok := goDeclHead(data, ptr.Symbol)
	if !ok {
		return "no declaration of `" + ptr.Symbol + "`"
	}
	fmt.Fprintf(p.w, "  %s (%s:%d):\n", ptr.Symbol, ptr.File, line)
	for l := range strings.SplitSeq(text, "\n") {
		fmt.Fprintf(p.w, "    %s\n", l)
	}
	callers, miss := p.finder.fileCallers(ticketspec.FileEntry{File: ptr.File, Func: ptr.Symbol}, p.rgOK)
	switch {
	case miss != "":
		return miss
	case callers == "" && !p.rgOK:
		fmt.Fprintln(p.w, "  callers: not read (no gopls result and rg is not on PATH)")
	case callers == "":
		fmt.Fprintln(p.w, "  callers: none found")
	default:
		fmt.Fprintf(p.w, "  callers: %s\n", callers)
	}
	return ""
}

// textSymbol is the symbol of a file gopls cannot read: the first rg hits.
func (p *contextPack) textSymbol(ptr pointer) string {
	if !p.rgOK {
		return "rg is not on PATH"
	}
	name := lastSegment(ptr.Symbol)
	cmd := p.finder.command(context.Background(), "rg", "-n", "--no-heading", "-w", "-F", "-e", name, ptr.File)
	out, _ := cmd.Output()
	hits := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(hits) == 0 || hits[0] == "" {
		return "no `" + name + "` in the file"
	}
	for _, h := range hits[:min(len(hits), maxTextHits)] {
		fmt.Fprintf(p.w, "  %s\n", strings.TrimSpace(h))
	}
	if len(hits) > maxTextHits {
		fmt.Fprintf(p.w, "  ... and %d more hits (rg -n -w -F '%s' %s)\n", len(hits)-maxTextHits, name, ptr.File)
	}
	return ""
}

// packageDigest prints the test files of a directory once per run, and the
// helpers of the test file that belongs to each pointed-at file, once per
// file. A directory's other test files hold other tickets' helpers, so they
// are listed and not read.
func (p *contextPack) packageDigest(slug, key string, pointed []string) {
	kind, dir, _ := strings.Cut(key, ":")
	if first, ok := p.seen[key]; ok {
		fmt.Fprintf(p.w, "package %s: tests and helpers as in ticket %s above\n", dir, first)
	} else {
		p.seen[key] = slug
		p.listTests(kind, dir)
	}
	for _, file := range pointed {
		if first, ok := p.seen["helpers:"+file]; ok {
			if first != slug {
				fmt.Fprintf(p.w, "helpers of %s: as in ticket %s above\n", file, first)
			}
			continue
		}
		p.seen["helpers:"+file] = slug
		own := ownTestFiles(p.root, kind, file)
		for _, test := range own {
			data, err := os.ReadFile(filepath.Join(p.root, test))
			if err != nil {
				continue
			}
			var helpers []string
			switch kind {
			case "ts":
				helpers = tsHelpers(filepath.Dir(test), filepath.Base(test), data)
			case "py":
				helpers = pyHelpers(filepath.Dir(test), filepath.Base(test), data)
			default:
				helpers = testHelpers(filepath.Dir(test), filepath.Base(test), data)
			}
			for _, h := range helpers[:min(len(helpers), maxHelpers)] {
				fmt.Fprintf(p.w, "  helper %s\n", h)
			}
			if len(helpers) > maxHelpers {
				fmt.Fprintf(p.w, "  ... and %d more helpers in %s\n", len(helpers)-maxHelpers, test)
			}
		}
	}
}

// listTests prints the test files of dir with their line counts.
func (p *contextPack) listTests(kind, dir string) {
	entries, err := os.ReadDir(filepath.Join(p.root, dir))
	if err != nil {
		return
	}
	var files []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !isTestFile(kind, name) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(p.root, dir, name))
		if err != nil {
			continue
		}
		files = append(files, fmt.Sprintf("%s (%d lines)", name, bytes.Count(data, []byte("\n"))))
	}
	label := "package"
	if kind != "go" {
		label = "directory"
	}
	if len(files) == 0 {
		fmt.Fprintf(p.w, "%s %s: no test files\n", label, dir)
		return
	}
	fmt.Fprintf(p.w, "%s %s: test files: %s\n", label, dir, strings.Join(files, ", "))
}

func isTestFile(kind, name string) bool {
	switch kind {
	case "ts":
		return isTS(name) && testFileRe.MatchString(name)
	case "py":
		return pyTestFileRe.MatchString(filepath.Base(name))
	}
	return strings.HasSuffix(name, "_test.go")
}

// ownTestFiles are the test files of file that exist: the file itself when it
// is a test, else `x_test.go` for `x.go`, `x.test.ts(x)` or `x.e2e.ts` for
// `x.ts(x)`, and for `d/x.py` `d/test_x.py`, `d/x_test.py`, `d/tests/test_x.py`
// or `tests/test_x.py`.
func ownTestFiles(root, kind, file string) []string {
	base := file
	var names []string
	switch {
	case isTestFile(kind, file):
		return []string{file}
	case kind == "ts":
		base = strings.TrimSuffix(strings.TrimSuffix(file, ".tsx"), ".ts")
		names = []string{base + ".test.ts", base + ".test.tsx", base + ".e2e.ts"}
	case kind == "py":
		names = pyTestNames(file)
	default:
		names = []string{strings.TrimSuffix(file, ".go") + "_test.go"}
	}
	var out []string
	for _, n := range names {
		if _, err := os.Stat(filepath.Join(root, n)); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// testHelpers is one line per top-level function of a test file that is not a
// test entry point: `signature (file:line)`.
func testHelpers(dir, name string, data []byte) []string {
	fset := token.NewFileSet()
	file, _ := parser.ParseFile(fset, "", data, parser.SkipObjectResolution)
	if file == nil {
		return nil
	}
	var out []string
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || testEntryRe.MatchString(fn.Name.Name) {
			continue
		}
		out = append(out, fmt.Sprintf("%s (%s:%d)", squashSig(declSource(fset, data, fn.Pos(), fn.Type.End())), filepath.Join(dir, name), fset.Position(fn.Pos()).Line))
	}
	return out
}

func declSource(fset *token.FileSet, data []byte, from, to token.Pos) string {
	return string(data[fset.Position(from).Offset:fset.Position(to).Offset])
}

// goDeclHead is the 1-based line and the head of a declaration: a function's
// signature without its body, a type declaration cut at maxTypeLines, the first
// line of a var or const. "Type.Method" matches a method of Type.
func goDeclHead(data []byte, name string) (line int, text string, ok bool) {
	fset := token.NewFileSet()
	file, _ := parser.ParseFile(fset, "", data, parser.SkipObjectResolution)
	if file == nil {
		return 0, "", false
	}
	typ, method, dotted := strings.Cut(name, ".")
	if dotted {
		name = method
	}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Name.Name != name || dotted && recvName(d) != typ {
				continue
			}
			return fset.Position(d.Pos()).Line, squashSig(declSource(fset, data, d.Pos(), d.Type.End())), true
		case *ast.GenDecl:
			if dotted {
				continue
			}
			for _, spec := range d.Specs {
				if text, ok := specHead(fset, data, d, spec, name); ok {
					return fset.Position(spec.Pos()).Line, text, true
				}
			}
		}
	}
	return 0, "", false
}

func specHead(fset *token.FileSet, data []byte, d *ast.GenDecl, spec ast.Spec, name string) (string, bool) {
	switch s := spec.(type) {
	case *ast.TypeSpec:
		if s.Name.Name != name {
			return "", false
		}
		text := "type " + declSource(fset, data, s.Pos(), s.End())
		lines := strings.Split(text, "\n")
		if len(lines) > maxTypeLines {
			lines = append(lines[:maxTypeLines], "...")
		}
		return strings.Join(lines, "\n"), true
	case *ast.ValueSpec:
		for _, n := range s.Names {
			if n.Name == name {
				first, _, _ := strings.Cut(declSource(fset, data, s.Pos(), s.End()), "\n")
				return d.Tok.String() + " " + first, true
			}
		}
	}
	return "", false
}

// recvName is the receiver type name of a method, or "".
func recvName(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return ""
	}
	t := fn.Recv.List[0].Type
	for {
		switch x := t.(type) {
		case *ast.StarExpr:
			t = x.X
		case *ast.IndexExpr:
			t = x.X
		case *ast.IndexListExpr:
			t = x.X
		case *ast.Ident:
			return x.Name
		default:
			return ""
		}
	}
}

const maxSigChars = 120

var (
	spacesRe  = regexp.MustCompile(`\s+`)
	paddingRe = regexp.MustCompile(`([(\[]) | ([)\]])|,\s*([)\]])`)
)

// squashSig joins a signature onto one line and cuts it at maxSigChars.
func squashSig(sig string) string {
	sig = strings.TrimSpace(spacesRe.ReplaceAllString(sig, " "))
	sig = paddingRe.ReplaceAllString(sig, "$1$2$3")
	if len(sig) > maxSigChars {
		sig = strings.TrimSpace(sig[:maxSigChars]) + " ..."
	}
	return sig
}

// newContextFinder is the caller finder of `draft context`: a longer gopls
// budget, and no declaration line among the rg callers.
func newContextFinder(root, commit string, env []string, noLSP bool) *callerFinder {
	f := newCallerFinder(root, commit, env, noLSP)
	f.goplsFirst, f.goplsTotal, f.dropDecl = contextGoplsFirst, contextGoplsTotal, true
	return f
}
