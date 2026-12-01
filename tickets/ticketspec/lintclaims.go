package ticketspec

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/elentok/gx/tickets/schema"
)

// LintEntry is one ticket the claim lint reads: a manifest entry (Name is its
// slug) or an epic ticket (Name is its ID).
type LintEntry struct {
	Name      string
	Type      string
	Body      string
	BlockedBy []string
}

// CommandProblem is one thing wrong with a quoted gx command. Words and Flag
// say what to look for when deciding whether the name is planned.
type CommandProblem struct {
	Words []string // subcommand words up to and including the unknown one
	Flag  string   // the unknown flag, with Words naming its command
	Text  string
}

// LintEnv holds everything the checks look names up in. Command is gx's own
// command tree. Root is the repo root; a nil GoTests or Flows skips that check.
type LintEnv struct {
	Root    string
	Command func(words, flags []string) []CommandProblem
	GoTests []string
	Flows   map[int]bool
	TopDirs []string
	// Basenames is every file name in the repo; nil skips the bare-file check.
	Basenames map[string]bool
}

// LintFinding is one line of the lint's output.
type LintFinding struct {
	Entry string
	Text  string
	// Refuses is true for a miss that stops the run: one in an implement or
	// research ticket.
	Refuses bool
}

// LintReport is the lint's result, in print order: Misses, Warnings, Planned,
// Pending, Skipped.
type LintReport struct {
	Misses   []LintFinding
	Warnings []LintFinding
	Planned  []LintFinding
	// Pending are names that cannot be judged yet: a blocker whose body is not
	// written may still say it creates them.
	Pending []LintFinding
	Skipped []string
}

// Refused reports whether any miss stops the run.
func (r LintReport) Refused() bool {
	for _, m := range r.Misses {
		if m.Refuses {
			return true
		}
	}
	return false
}

// LintClaims checks the names in the bodies of entries. existing are the epic's
// tickets that a blocked_by ID can name; entries may repeat some of them.
func LintClaims(entries, existing []LintEntry, env LintEnv) LintReport {
	var r LintReport
	if env.GoTests == nil {
		r.Skipped = append(r.Skipped, "-run patterns: no Go test files found")
	}
	if env.Flows == nil {
		r.Skipped = append(r.Skipped, "flow ids: no flow catalog (webui/e2e/CATALOG.md) found")
	}
	byName := map[string]LintEntry{}
	for _, e := range existing {
		byName[e.Name] = e
	}
	for _, e := range entries {
		byName[e.Name] = e
	}
	all := append(append([]LintEntry{}, existing...), entries...)
	for _, e := range entries {
		var pb strings.Builder
		pb.WriteString(plannedText(e, byName))
		if e.Type == string(schema.TypeVerify) {
			for _, o := range all {
				if o.Type == string(schema.TypeImplement) {
					fmt.Fprintln(&pb, buildText(o))
				}
			}
		}
		planned := pb.String()
		unwritten := unwrittenBlocker(e, byName)
		if HasDraftMarker(e.Body) {
			r.Misses = append(r.Misses, LintFinding{e.Name, "still has a " + DraftMarker + " marker: write What to build and Acceptance criteria", true})
		}
		if seamNotVerifiedRe.MatchString(e.Body) {
			r.Warnings = append(r.Warnings, LintFinding{e.Name, "seam not verified: run its setup once, unless running is impractical", false})
		}
		for _, c := range ExtractClaims(e.Body, env.TopDirs) {
			if c.Kind == ClaimLineRef {
				r.Warnings = append(r.Warnings, LintFinding{e.Name, fmt.Sprintf("%s: name a symbol, not a line", c.Text), false})
				continue
			}
			for _, p := range claimProblems(c, env) {
				f := LintFinding{Entry: e.Name, Text: p.text}
				switch {
				case p.planned != nil && p.planned(planned):
					r.Planned = append(r.Planned, f)
				case e.Type == string(schema.TypeVerify):
					r.Warnings = append(r.Warnings, f)
				case p.planned != nil && unwritten != "":
					f.Text += fmt.Sprintf(" (unchecked until %s is written)", unwritten)
					r.Pending = append(r.Pending, f)
				default:
					f.Refuses = e.Type == string(schema.TypeImplement) || e.Type == string(schema.TypeResearch)
					r.Misses = append(r.Misses, f)
				}
			}
		}
	}
	return r
}

// ClaimMisses returns one line for every command, path, test pattern or flow id
// in body that env cannot find and that planned does not mark as created.
func ClaimMisses(body string, env LintEnv, planned string) []string {
	var out []string
	for _, c := range ExtractClaims(body, env.TopDirs) {
		if c.Kind == ClaimLineRef {
			continue
		}
		for _, p := range claimProblems(c, env) {
			if p.planned == nil || !p.planned(planned) {
				out = append(out, p.text)
			}
		}
	}
	return out
}

func buildText(e LintEntry) string {
	return schema.Section(e.Body, "What to build") + "\n" + schema.Section(e.Body, "Acceptance criteria")
}

// plannedText is What to build and Acceptance criteria of e and of every
// transitive blocker that byName can resolve.
func plannedText(e LintEntry, byName map[string]LintEntry) string {
	var sb strings.Builder
	for _, x := range withBlockers(e, byName) {
		fmt.Fprintln(&sb, buildText(x))
	}
	return sb.String()
}

// unwrittenBlocker names a transitive blocker of e that still has the draft
// marker, or "".
func unwrittenBlocker(e LintEntry, byName map[string]LintEntry) string {
	for _, x := range withBlockers(e, byName)[1:] {
		if HasDraftMarker(x.Body) {
			return x.Name
		}
	}
	return ""
}

// withBlockers is e followed by every transitive blocker byName can resolve.
func withBlockers(e LintEntry, byName map[string]LintEntry) []LintEntry {
	var out []LintEntry
	seen := map[string]bool{e.Name: true}
	var visit func(LintEntry)
	visit = func(x LintEntry) {
		out = append(out, x)
		for _, ref := range x.BlockedBy {
			if b, ok := byName[ref]; ok && !seen[ref] {
				seen[ref] = true
				visit(b)
			}
		}
	}
	visit(e)
	return out
}

type claimProblem struct {
	text    string
	planned func(sections string) bool // nil: a name that can never be planned
}

func claimProblems(c Claim, env LintEnv) []claimProblem {
	switch c.Kind {
	case ClaimCommand:
		if env.Command == nil {
			return nil
		}
		var out []claimProblem
		for _, p := range env.Command(c.Words, c.Flags) {
			out = append(out, claimProblem{c.Text + ": " + p.Text, createdCommand("gx "+strings.Join(p.Words, " "), p.Flag)})
		}
		return out
	case ClaimPath, ClaimFileFunc:
		return fileProblems(c, env)
	case ClaimBareFile:
		if env.Basenames == nil || env.Basenames[c.File] {
			return nil
		}
		return []claimProblem{{c.Text + ": no such file anywhere in the repo", created(c.File)}}
	case ClaimTestPattern:
		if env.GoTests == nil {
			return nil
		}
		if msg := testPatternProblem(c.Pattern, env.GoTests); msg != "" {
			// A creation word marks the test's name, which the pattern may anchor.
			literal, name := created(c.Pattern), created(strings.TrimSuffix(strings.TrimPrefix(c.Pattern, "^"), "$"))
			planned := func(s string) bool { return literal(s) || name(s) }
			return []claimProblem{{c.Text + ": " + msg, planned}}
		}
	case ClaimFlow:
		return flowProblems(c, env)
	case ClaimBanned:
		return []claimProblem{{c.Text + ": " + c.Reason, nil}}
	case ClaimRawTest:
		return []claimProblem{{c.Text + ": raw test command in a scoped run: write `gx brief go-test` or `gx brief -C webui vitest`", nil}}
	}
	return nil
}

func fileProblems(c Claim, env LintEnv) []claimProblem {
	path := filepath.FromSlash(c.File)
	if !filepath.IsAbs(path) {
		path = filepath.Join(env.Root, path)
	}
	data, err := os.ReadFile(path)
	// On a case-insensitive filesystem (macOS) the read succeeds against the clashing name.
	if err == nil && !hasExactName(path) {
		if clash := caseClash(path); clash != "" {
			return []claimProblem{{c.Text + ": differs only by case from existing " + clash, nil}}
		}
	}
	if err != nil {
		if info, serr := os.Stat(path); serr == nil && info.IsDir() && c.Kind == ClaimPath {
			return nil
		}
		// Never plannable: a file that collides by case breaks the build on a
		// case-insensitive filesystem however the ticket words it.
		if clash := caseClash(path); clash != "" {
			return []claimProblem{{c.Text + ": differs only by case from existing " + clash, nil}}
		}
		return []claimProblem{{c.Text + ": no such file", created(c.File)}}
	}
	if c.Kind == ClaimFileFunc && strings.HasSuffix(c.File, ".go") {
		re := regexp.MustCompile(`(?m)^(func\s+(\([^)]*\)\s*)?|type\s+|var\s+|const\s+)` + regexp.QuoteMeta(c.Func) + `\b`)
		if !re.Match(data) {
			return []claimProblem{{c.Text + ": no such function in " + c.File, created(c.Func)}}
		}
	}
	return nil
}

// hasExactName reports whether the path's directory lists its base name with exactly that case.
func hasExactName(path string) bool {
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return true
	}
	want := filepath.Base(path)
	for _, e := range entries {
		if e.Name() == want {
			return true
		}
	}
	return false
}

// tsFamilyExts are the extensions TypeScript treats as one namespace: it rejects
// two files whose names differ only in case (TS1149) whatever their extension.
var tsFamilyExts = map[string]bool{".ts": true, ".tsx": true, ".js": true, ".jsx": true, ".mts": true, ".cts": true}

// caseClash returns the name of a sibling of the missing path that matches its
// full base name case-insensitively but not exactly (foo.tsx beside Foo.tsx), or
// that differs only by stem case when both are in the TS/JS family (taskCommand.ts
// beside TaskCommand.tsx), or "".
func caseClash(path string) string {
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return ""
	}
	want := filepath.Base(path)
	wantExt := filepath.Ext(want)
	wantStem := strings.TrimSuffix(want, wantExt)
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || name == want {
			continue
		}
		if strings.EqualFold(name, want) {
			return name
		}
		ext := filepath.Ext(name)
		stem := strings.TrimSuffix(name, ext)
		if tsFamilyExts[wantExt] && tsFamilyExts[ext] && stem != wantStem && strings.EqualFold(stem, wantStem) {
			return name
		}
	}
	return ""
}

// LoadBasenames returns the set of file names anywhere under root.
func LoadBasenames(root string) map[string]bool {
	names := map[string]bool{}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if skipWalkDirs[d.Name()] && p != root {
				return filepath.SkipDir
			}
			return nil
		}
		names[d.Name()] = true
		return nil
	})
	return names
}

func testPatternProblem(pattern string, tests []string) string {
	top, _, _ := strings.Cut(pattern, "/")
	re, err := regexp.Compile(top)
	if err != nil {
		return "invalid pattern: " + err.Error()
	}
	if slices.ContainsFunc(tests, re.MatchString) {
		return ""
	}
	return "matches no Test function"
}

func flowProblems(c Claim, env LintEnv) []claimProblem {
	if env.Flows == nil {
		return nil
	}
	taken := env.Flows[c.Flow]
	switch {
	case c.New && taken:
		return []claimProblem{{fmt.Sprintf("%s: flow %d is already in the catalog", c.Text, c.Flow), nil}}
	case !c.New && !taken:
		re := regexp.MustCompile(fmt.Sprintf(`(?i)new flow %d\b`, c.Flow))
		return []claimProblem{{fmt.Sprintf("%s: flow %d is not in the catalog", c.Text, c.Flow), re.MatchString}}
	}
	return nil
}

var (
	// Only the author's label: draft's "rg result, not verified" is about callers.
	seamNotVerifiedRe = regexp.MustCompile(`(?i)\bseam\s+not\s+verified\b`)

	goTestFuncRe = regexp.MustCompile(`(?m)^func (Test\w*)\(`)
	// A catalog entry is a "## N. title" heading or a bold "**N. title**".
	flowEntryRe    = regexp.MustCompile(`(?m)(?:^## |\*\*)(\d+)\. `)
	numberedTestRe = regexp.MustCompile("\\btest(?:\\.\\w+)?\\(\\s*[\"'`](\\d+)\\. ")
	skipWalkDirs   = map[string]bool{".git": true, "node_modules": true, ".worktrees": true, "vendor": true}
)

// LoadGoTestNames returns the Test function names in the repo's Go test files,
// or nil when there are none.
func LoadGoTestNames(root string) []string {
	var names []string
	found := false
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if skipWalkDirs[d.Name()] && p != root {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, "_test.go") {
			return nil
		}
		found = true
		if data, err := os.ReadFile(p); err == nil {
			for _, m := range goTestFuncRe.FindAllSubmatch(data, -1) {
				names = append(names, string(m[1]))
			}
		}
		return nil
	})
	if found && names == nil {
		names = []string{}
	}
	return names
}

// LoadFlowCatalog returns the flow numbers the repo uses: the entries of
// webui/e2e/CATALOG.md and the numbered test titles of the flow files beside it.
// It is nil when the catalog does not exist.
func LoadFlowCatalog(root string) map[int]bool {
	dir := filepath.Join(root, "webui", "e2e")
	data, err := os.ReadFile(filepath.Join(dir, "CATALOG.md"))
	if err != nil {
		return nil
	}
	flows := map[int]bool{}
	add := func(re *regexp.Regexp, text []byte) {
		for _, m := range re.FindAllSubmatch(text, -1) {
			n, _ := strconv.Atoi(string(m[1]))
			flows[n] = true
		}
	}
	add(flowEntryRe, data)
	files, _ := filepath.Glob(filepath.Join(dir, "*.e2e.ts"))
	for _, f := range files {
		if source, err := os.ReadFile(f); err == nil {
			add(numberedTestRe, source)
		}
	}
	return flows
}
