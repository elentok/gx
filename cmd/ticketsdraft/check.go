package ticketsdraft

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/elentok/gx/cmd/claimlint"
	"github.com/elentok/gx/tickets/ticketspec"
)

const (
	maxCallerLines = 12
	// A slow gopls falls back to rg rather than stalling the draft.
	goplsTimeout = 8 * time.Second
)

// LookupOptions say how Lookup reads a plan's names.
type LookupOptions struct {
	// Env is what the claim lint of the skeleton bodies looks names up in.
	Env     ticketspec.LintEnv
	Environ []string
	NoGopls bool
	// Fact selects the claims that become a ticket's code facts.
	Fact func(ticketspec.CodeClaim) bool
}

// Found is what Lookup has to report.
type Found struct {
	// Misses are the names the plan cites that the checkout lacks and that no
	// ticket creates.
	Misses []string
	// LeftOut are the ids of ticket claims that Fact rejected.
	LeftOut   []string
	GoplsNote string
}

// Lookup fills in each ticket's code facts, caller lists and seam facts, and
// looks up in the checkout every name the plan cites. `gx tickets draft` and
// `gx tickets check-plan` share it, so a checked plan drafts without misses.
func Lookup(plan *ticketspec.DraftPlan, co claimlint.Checkout, o LookupOptions) Found {
	var found Found
	for i := range plan.Tickets {
		t := &plan.Tickets[i]
		facts, left := plan.FactsFor(t.Slug, o.Fact)
		t.Facts = facts
		for _, id := range left {
			if !slices.Contains(found.LeftOut, id) {
				found.LeftOut = append(found.LeftOut, id)
			}
		}
	}
	finder := newCallerFinder(co.Root, co.Commit, o.Environ, o.NoGopls)
	symbolMisses, callers := draftMisses(plan, co.Root, finder)
	for i := range plan.Tickets {
		plan.Tickets[i].Callers = callers
	}
	for _, t := range plan.Tickets {
		body := ticketspec.RenderDraftBody(t, plan.Scenario, ticketspec.WriterParts{})
		for _, m := range ticketspec.ClaimMisses(body, o.Env, plan.PlannedNames(t.Slug)) {
			found.Misses = append(found.Misses, t.Slug+": "+m)
		}
	}
	found.Misses = append(found.Misses, symbolMisses...)
	found.GoplsNote = finder.goplsNote()
	return found
}

// draftMisses is one line per symbol, helper, make target or Playwright
// pattern the plan names that the checkout at root lacks, plus the callers of
// every plan symbol. The judgment checks (what a change hides, which side
// wins, signature fallout) are the agent's: nothing here claims one.
func draftMisses(plan *ticketspec.DraftPlan, root string, finder *callerFinder) (misses []string, callers map[string]string) {
	symbols := planSymbols(plan)
	callers = map[string]string{}
	rgOK := true
	if _, err := exec.LookPath("rg"); err != nil {
		rgOK = false
		misses = append(misses, "symbols: rg not found on PATH, so symbol existence and callers are unchecked")
	}
	if rgOK {
		for _, s := range symbols {
			text, found := finder.callers(s)
			if !found {
				for _, t := range plan.Tickets {
					if (slices.Contains(t.EntrySymbols, s) || slices.Contains(t.ChangedSymbols, s)) && !plan.CreatesName(t.Slug, s) {
						misses = append(misses, t.Slug+": `"+s+"`: no such symbol")
					}
				}
				continue
			}
			callers[s] = text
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
	noRemote     bool
	// goplsDeadline is one time budget for every gopls call of the run, set
	// at the first call. refs caches output by definition, so symbols that
	// share a declaration cost one process.
	goplsDeadline time.Time
	refs          map[position]string
	// goplsFailure is the first gopls failure of the run; rgFallbacks counts
	// the symbols answered by rg after it.
	goplsFailure string
	rgFallbacks  int
}

func newCallerFinder(root, commit string, env []string, noGopls bool) *callerFinder {
	_, err := exec.LookPath("gopls")
	return &callerFinder{root: root, commit: commit, env: env, gopls: err == nil && !noGopls}
}

// goplsNote is the one-line notice that gopls failed and rg stood in, or "".
func (f *callerFinder) goplsNote() string {
	if f.goplsFailure == "" {
		return ""
	}
	return fmt.Sprintf("gopls failed (%s); used rg for %d symbol(s)", f.goplsFailure, f.rgFallbacks)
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
// exists at all. Go symbols go through gopls when it is on PATH; every `gopls
// -remote=auto` call of a run shares one daemon, so that is one session.
func (f *callerFinder) callers(symbol string) (string, bool) {
	name := symbol[strings.LastIndex(symbol, ".")+1:]
	if f.gopls {
		if pos, ok := f.goDefinition(name); ok {
			out, err := f.cachedReferences(pos)
			if err == nil {
				return fmt.Sprintf("verified at %s: %s", f.commit, f.summarize(refLines(out))), true
			}
			f.failGopls(out, err)
		}
	}
	lines := f.rgLines(name)
	if len(lines) == 0 {
		return "", false
	}
	if f.goplsFailure != "" {
		f.rgFallbacks++
	}
	return "rg result, not verified: " + f.summarize(lines) + checkWith(name), true
}

// goplsReferences prefers the shared daemon. When the daemon cannot be dialed
// (seen even unsandboxed) it runs in-process and stays there for the rest of
// the run, so the dial failure is paid once.
func (f *callerFinder) goplsReferences(pos position) (string, error) {
	if f.goplsDeadline.IsZero() {
		f.goplsDeadline = time.Now().Add(goplsTimeout)
	}
	run := func(args ...string) (string, error) {
		ctx, cancel := context.WithDeadline(context.Background(), f.goplsDeadline)
		defer cancel()
		out, err := f.command(ctx, "gopls", args...).CombinedOutput()
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return string(out), err
	}
	if !f.noRemote {
		out, err := run("-remote=auto", "references", pos.String())
		if err == nil {
			return out, nil
		}
		f.noRemote = true
	}
	return run("references", pos.String())
}

// cachedReferences runs gopls once per declaration.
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

// notSpecs keeps the specs and stored ticket plans out of symbol searches: a
// plan that names a symbol would otherwise prove that it exists.
const notSpecs = "!docs/specs/**"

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
	cmd := f.command(context.Background(), "rg", append(slices.Clone(rgWordArgs), name, "-g", notSpecs, ".")...)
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
