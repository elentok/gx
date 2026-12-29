package ticketsdraft

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/elentok/gx/tickets/ticketspec"
)

const (
	maxCallerLines = 12
	// A slow gopls falls back to rg rather than stalling the draft. The first
	// call starts the server and loads the workspace, so it may use
	// goplsFirstTimeout; the whole run is bounded by goplsTotalTimeout.
	goplsFirstTimeout = 30 * time.Second
	goplsTotalTimeout = 45 * time.Second
	// goplsShutdownTimeout is how long a server may take to end before it is
	// killed.
	goplsShutdownTimeout = time.Second
)

// claimMisses runs the claim lint on each ticket's rendered body, keyed by
// BodyFileName.
func claimMisses(plan *ticketspec.DraftPlan, root string, bodies map[string]string) []string {
	env := ticketspec.NewLintEnv(root, nil)
	var misses []string
	for _, t := range plan.Tickets {
		for _, m := range ticketspec.ClaimMisses(bodies[t.BodyFileName()], env) {
			misses = append(misses, t.Slug+": "+m)
		}
	}
	return misses
}

// draftMisses is one line per entry, helper, make target or Playwright
// pattern the plan names that the checkout at root lacks, plus the callers of
// every plan symbol. A missing file that claimMisses reports is not repeated
// here. The judgment checks (what a change hides, which side wins, signature
// fallout) are the agent's: nothing here claims one.
func draftMisses(plan *ticketspec.DraftPlan, root string, finder *callerFinder) (misses []string, callers map[string]string) {
	symbols := planSymbols(plan)
	callers = map[string]string{}
	rgOK := true
	if _, err := exec.LookPath("rg"); err != nil {
		rgOK = false
		misses = append(misses, "symbols: rg not found on PATH, so symbol existence and callers are unchecked")
	}
	topDirs := ticketspec.TopLevelDirs(root)
	for _, s := range symbols {
		var text, miss string
		if file, ok := ticketspec.ParseFileEntry(s, topDirs); ok {
			text, miss = finder.fileCallers(file, rgOK)
		} else if rgOK {
			var found bool
			if text, found = finder.callers(s); !found {
				miss = "no such symbol"
			}
		}
		if text != "" {
			callers[s] = text
		}
		if miss == "" {
			continue
		}
		for _, t := range plan.Tickets {
			if slices.Contains(t.EntrySymbols, s) || slices.Contains(t.ChangedSymbols, s) {
				misses = append(misses, t.Slug+": `"+s+"`: "+miss)
			}
		}
	}
	misses = append(misses, draftFacts(plan, root, finder, rgOK)...)
	return misses, callers
}

// planSymbols is every entry and changed symbol of the plan, once.
func planSymbols(plan *ticketspec.DraftPlan) []string {
	var out []string
	for _, t := range plan.Tickets {
		for _, s := range append(slices.Clone(t.EntrySymbols), t.ChangedSymbols...) {
			if !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
	}
	return out
}

type callerFinder struct {
	root, commit string
	env          []string
	gopls        bool
	// server is the run's gopls, started at the first call and ended by close.
	server *lspClient
	// goplsDeadline is one time budget for every gopls call of the run, set
	// at the first call. refs caches output by definition, so symbols that
	// share a declaration cost one call.
	goplsDeadline time.Time
	// goplsFirst and goplsTotal override goplsFirstTimeout and
	// goplsTotalTimeout; zero keeps them. firstDeadline bounds the first call
	// until it returns.
	goplsFirst, goplsTotal time.Duration
	firstDeadline          time.Time
	firstDone              bool
	// epic is the project:epic address every logged call carries.
	epic string
	// dropDecl leaves the declaration line out of an rg caller list.
	dropDecl bool
	refs     map[position]string
	// goplsFailure is the first gopls failure of the run; rgFallbacks counts
	// the symbols answered by rg after it.
	goplsFailure string
	rgFallbacks  int
	// emptyAnswers counts the symbols gopls answered with no references at all.
	// That is legal for a symbol nobody calls, but also what a broken workspace
	// returns, so rg answers instead and the note says so.
	emptyAnswers int
}

func newCallerFinder(root, commit string, env []string, noLSP bool) *callerFinder {
	_, err := exec.LookPath("gopls")
	return &callerFinder{root: root, commit: commit, env: env, gopls: err == nil && !noLSP}
}

// goplsNote is the one-line notice that gopls failed or answered nothing and rg
// stood in, or "".
func (f *callerFinder) goplsNote() string {
	var notes []string
	if f.goplsFailure != "" {
		notes = append(notes, fmt.Sprintf("gopls failed (%s); used rg for %d symbol(s)", f.goplsFailure, f.rgFallbacks))
	}
	if f.emptyAnswers > 0 {
		notes = append(notes, fmt.Sprintf("gopls returned no references; used rg for %d symbol(s)", f.emptyAnswers))
	}
	return strings.Join(notes, "; ")
}

// failGopls turns gopls off for the rest of the run and remembers why.
func (f *callerFinder) failGopls(out string, err error) {
	f.gopls = false
	if f.goplsFailure != "" {
		return
	}
	reason, _, _ := strings.Cut(strings.TrimSpace(out), "\n")
	if errors.Is(err, context.DeadlineExceeded) {
		reason = "timed out"
	}
	if reason == "" {
		reason = err.Error()
	}
	f.goplsFailure = reason
}

func (f *callerFinder) command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = f.root
	cmd.Env = append([]string{}, f.env...)
	return cmd
}

// callers returns the labelled caller list of symbol and whether the symbol
// exists at all. Go symbols go through gopls when it is on PATH; refs caches
// the output per declaration.
func (f *callerFinder) callers(symbol string) (string, bool) {
	name := lastSegment(symbol)
	if f.gopls {
		if pos, ok := f.goDefinition(name); ok {
			if list, ok := f.goplsCallers(pos); ok {
				return list, true
			}
		}
	}
	return f.rgCallers(name)
}

// fileCallers returns the caller list of a "file:Func" entry, resolved at the
// declaration in that file, and why the entry does not check out. A plain file
// has no list.
func (f *callerFinder) fileCallers(e ticketspec.FileEntry, rgOK bool) (list, miss string) {
	path := e.File
	if !filepath.IsAbs(path) {
		path = filepath.Join(f.root, path)
	}
	if _, err := os.Stat(path); err != nil {
		if e.Unchecked {
			return "", "no such file"
		}
		return "", ""
	}
	if e.Func == "" {
		return "", ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", ""
	}
	name := lastSegment(e.Func)
	var decl string
	if strings.HasSuffix(e.File, ".go") {
		// The claim lint reports a missing declaration.
		line, col, ok := ticketspec.FindGoDecl(data, e.Func)
		if !ok {
			return "", ""
		}
		decl = fmt.Sprintf("%s:%d", e.File, line)
		if f.gopls {
			if list, ok := f.goplsCallers(position{e.File, line, col}); ok {
				return list, ""
			}
		}
	} else if !regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`).Match(data) {
		return "", "no `" + name + "` in " + e.File
	}
	if rgOK {
		list, _ = f.rgCallers(name)
		if f.dropDecl && decl != "" {
			list = f.dropLine(name, decl)
		}
	}
	return list, ""
}

func lastSegment(symbol string) string { return symbol[strings.LastIndex(symbol, ".")+1:] }

// dropLine is the rg caller list of name without the file:line skip.
func (f *callerFinder) dropLine(name, skip string) string {
	var lines []string
	for _, l := range f.rgLines(name) {
		if l != skip {
			lines = append(lines, l)
		}
	}
	return "rg result, not verified: " + f.summarize(lines) + checkWith(name)
}

// goplsCallers is the verified caller list of the declaration at pos. A failure
// turns gopls off. An empty answer does not: the caller falls back to rg for
// this symbol only.
func (f *callerFinder) goplsCallers(pos position) (string, bool) {
	out, err := f.cachedReferences(pos)
	if err != nil {
		f.failGopls(out, err)
		return "", false
	}
	if len(refLines(out)) == 0 {
		f.emptyAnswers++
		return "", false
	}
	return fmt.Sprintf("verified at %s: %s", f.commit, f.summarize(refLines(out))), true
}

// rgCallers is the unverified caller list of name, and whether rg found it.
func (f *callerFinder) rgCallers(name string) (string, bool) {
	lines := f.rgLines(name)
	if len(lines) == 0 {
		return "", false
	}
	if f.goplsFailure != "" {
		f.rgFallbacks++
	}
	return "rg result, not verified: " + f.summarize(lines) + checkWith(name), true
}

// goplsReferences asks the run's gopls for the references of pos, starting it
// at the first call, so the workspace loads once. It returns one
// path:line:col-col line per reference, as `gopls references` prints them; on a
// failure, what a dead server wrote to stderr. Every call is logged to
// lsp-calls.jsonl.
func (f *callerFinder) goplsReferences(pos position) (string, error) {
	if f.goplsDeadline.IsZero() {
		total := cmp.Or(f.goplsTotal, goplsTotalTimeout)
		f.goplsDeadline = time.Now().Add(total)
		f.firstDeadline = time.Now().Add(min(cmp.Or(f.goplsFirst, goplsFirstTimeout), total))
	}
	defer func() { f.firstDone = true }()
	deadline := f.goplsDeadline
	if !f.firstDone {
		deadline = f.firstDeadline
	}
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	start := time.Now()
	out, err := f.askGopls(ctx, pos)
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	logged := err
	if err == nil && out == "" {
		logged = errEmptyResult
	}
	f.logGoplsCall("references", pos.String(), start, logged)
	return out, err
}

func (f *callerFinder) askGopls(ctx context.Context, pos position) (string, error) {
	if f.server == nil {
		c, err := startLSP(ctx, "gopls", nil, f.root, f.env)
		f.server = c
		if err != nil {
			return f.dropGopls(err), err
		}
	}
	path := pos.file
	if !filepath.IsAbs(path) {
		path = filepath.Join(f.root, path)
	}
	// An unreadable file is left to gopls to report.
	text, _ := os.ReadFile(path)
	locs, err := f.server.locations(ctx, path, "go", string(text), pos.line, utf16Column(text, pos.line, pos.col))
	if err != nil {
		return f.dropGopls(err), err
	}
	lines := make([]string, 0, len(locs))
	for _, l := range locs {
		lines = append(lines, fmt.Sprintf("%s:%d:%d-%d", l.path(), l.Range.Start.Line+1, l.Range.Start.Character+1, l.Range.End.Character+1))
	}
	// The order of `gopls references`: by the text of the line.
	slices.Sort(lines)
	return strings.Join(lines, "\n"), nil
}

// dropGopls kills the server after a failed call and returns its stderr, unless
// the failure is its own answer or the deadline, which say more.
func (f *callerFinder) dropGopls(err error) string {
	if f.server == nil {
		return ""
	}
	f.server.Close()
	said := string(f.server.stderr.b)
	f.server = nil
	var answer lspAnswerError
	if errors.As(err, &answer) || errors.Is(err, context.DeadlineExceeded) {
		return ""
	}
	return said
}

// close ends the run's gopls. It is safe to call twice.
func (f *callerFinder) close() {
	if f.server == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), goplsShutdownTimeout)
	defer cancel()
	f.server.shutdown(ctx)
	f.server = nil
}

// utf16Column turns the 1-based byte column of a line of text into the 1-based
// UTF-16 column LSP counts in. A line it cannot find keeps col.
func utf16Column(text []byte, line, col int) int {
	lines := strings.Split(string(text), "\n")
	if line < 1 || line > len(lines) || col < 1 || col-1 > len(lines[line-1]) {
		return col
	}
	return len(utf16.Encode([]rune(lines[line-1][:col-1]))) + 1
}

// cachedReferences asks gopls once per declaration.
func (f *callerFinder) cachedReferences(pos position) (string, error) {
	if out, ok := f.refs[pos]; ok {
		return out, nil
	}
	out, err := f.goplsReferences(pos)
	if err == nil {
		if f.refs == nil {
			f.refs = map[position]string{}
		}
		f.refs[pos] = out
	}
	return out, err
}

// position is a source location, 1-based.
type position struct {
	file      string
	line, col int
}

func (p position) String() string { return fmt.Sprintf("%s:%d:%d", p.file, p.line, p.col) }

// defPattern matches the head of a Go declaration of name, unanchored so rg
// can use it; defRe anchors the same pattern to the line start.
func defPattern(name string) string {
	return `(?:func\s+(?:\([^)]*\)\s*)?|type\s+|var\s+|const\s+)(` + regexp.QuoteMeta(name) + `)\b`
}

// goDefinition returns the position of the Go declaration of name.
func (f *callerFinder) goDefinition(name string) (position, bool) {
	pattern := defPattern(name)
	re := regexp.MustCompile("^" + pattern)
	cmd := f.command(context.Background(), "rg", "-n", "--no-heading", "-g", "*.go", "-e", pattern, ".")
	out, _ := cmd.Output()
	for l := range strings.SplitSeq(string(out), "\n") {
		parts := strings.SplitN(l, ":", 3)
		if len(parts) < 3 {
			continue
		}
		line, err := strconv.Atoi(parts[1])
		if err != nil {
			continue
		}
		if m := re.FindStringSubmatchIndex(parts[2]); m != nil {
			return position{strings.TrimPrefix(parts[0], "./"), line, m[2] + 1}, true
		}
	}
	return position{}, false
}

var rgWordArgs = []string{"-n", "--no-heading", "-w", "-F", "-e"}

// checkWith is the suffix of an unverified label: the rg command the
// implementer runs to check it, narrowed by globs to the labelled files.
func checkWith(name string, globs ...string) string {
	words := append(append([]string{"rg"}, rgWordArgs...), "'"+name+"'")
	for _, g := range globs {
		words = append(words, "-g", "'"+g+"'")
	}
	return "; check: `" + strings.Join(append(words, "."), " ") + "`"
}

// rgLines is the file:line of every word match of name.
func (f *callerFinder) rgLines(name string) []string {
	cmd := f.command(context.Background(), "rg", append(slices.Clone(rgWordArgs), name, ".")...)
	out, _ := cmd.Output()
	var lines []string
	for l := range strings.SplitSeq(string(out), "\n") {
		if parts := strings.SplitN(l, ":", 3); len(parts) == 3 {
			lines = append(lines, strings.TrimPrefix(parts[0], "./")+":"+parts[1])
		}
	}
	return lines
}

// refLines turns gopls `file:line:col-col` lines into file:line.
func refLines(out string) []string {
	var lines []string
	for l := range strings.SplitSeq(out, "\n") {
		parts := strings.Split(strings.TrimSpace(l), ":")
		if len(parts) < 3 {
			continue
		}
		if _, err := strconv.Atoi(parts[len(parts)-2]); err != nil {
			continue
		}
		lines = append(lines, strings.Join(parts[:len(parts)-1], ":"))
	}
	return lines
}

func (f *callerFinder) summarize(lines []string) string {
	for i, l := range lines {
		lines[i] = strings.TrimPrefix(l, f.root+"/")
	}
	if len(lines) == 0 {
		return "none found"
	}
	if len(lines) > maxCallerLines {
		return fmt.Sprintf("%s, and %d more", strings.Join(lines[:maxCallerLines], ", "), len(lines)-maxCallerLines)
	}
	return strings.Join(lines, ", ")
}
