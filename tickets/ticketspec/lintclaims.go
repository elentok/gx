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

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/tickets/archivewrite"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketspec/claimpath"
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
	Words []string `json:"words"`          // subcommand words up to and including the unknown one
	Flag  string   `json:"flag,omitempty"` // the unknown flag, with Words naming its command
	Text  string   `json:"text"`
}

// LintEnv holds everything the checks look names up in. Command is gx's own
// command tree. Root is the repo root; a nil GoTests or Flows skips that check.
type LintEnv struct {
	Root    string
	Command func(words, flags []string) []CommandProblem
	GoTests []string
	Flows   map[int]bool
	TopDirs []string
	// Basenames is LoadBasenames' index; nil skips the bare-file check.
	Basenames map[string][]string
	// SizeLimits are the repo's declared line limits; nil skips the headroom
	// warnings. SizeSkip says why they could not be read.
	SizeLimits *check.SizeLimits
	SizeSkip   string
	Archive    *archivewrite.Archive // nil skips the archived-write warning
}

// WithArchive adds the archived epics of the project at projectDir.
func (env LintEnv) WithArchive(projectDir string) LintEnv {
	env.Archive = archivewrite.Load(projectDir)
	return env
}

// NewLintEnv looks names up in the checkout at root, and gx commands with
// command.
func NewLintEnv(root string, command func(words, flags []string) []CommandProblem) LintEnv {
	env := LintEnv{
		Root:      root,
		Command:   command,
		GoTests:   LoadGoTestNames(root),
		Flows:     LoadFlowCatalog(root),
		TopDirs:   TopLevelDirs(root),
		Basenames: LoadBasenames(root),
	}
	limits, err := check.SizeLimitsAt(root)
	if err != nil {
		env.SizeSkip = "size limits: " + err.Error()
	}
	env.SizeLimits = limits
	return env
}

// TopLevelDirs is the repo's top-level directories, without the hidden ones.
func TopLevelDirs(root string) []string {
	entries, _ := os.ReadDir(root)
	var dirs []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			dirs = append(dirs, e.Name())
		}
	}
	return dirs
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
// Skipped.
type LintReport struct {
	Misses   []LintFinding
	Warnings []LintFinding
	Planned  []LintFinding
	Skipped  []string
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

const draftMarkerMiss = "still has a " + DraftMarker + " marker: write every part it marks"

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
	if env.SizeSkip != "" {
		r.Skipped = append(r.Skipped, env.SizeSkip)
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
		if HasDraftMarker(e.Body) {
			r.Misses = append(r.Misses, LintFinding{e.Name, draftMarkerMiss, true})
		}
		// A blocker that is not written yet may be the one to create a missing
		// name. Publish still refuses that blocker's marker.
		unwritten := hasUnwrittenBlocker(e, byName)
		if seamNotVerifiedRe.MatchString(e.Body) {
			r.Warnings = append(r.Warnings, LintFinding{e.Name, "seam not verified: run its setup once, unless running is impractical", false})
		}
		claims := ExtractClaims(e.Body, env.TopDirs)
		for _, c := range claims {
			if c.Kind == ClaimLineRef {
				r.Warnings = append(r.Warnings, LintFinding{e.Name, fmt.Sprintf("%s: name a symbol, not a line", c.Text), false})
				continue
			}
			for _, p := range claimProblems(c, env) {
				f := LintFinding{Entry: e.Name, Text: p.text}
				switch {
				case p.planned != nil && p.planned(planned):
					r.Planned = append(r.Planned, f)
				case p.planned != nil && unwritten:
					f.Text = "pending an unwritten blocker: " + f.Text
					r.Warnings = append(r.Warnings, f)
				case e.Type == string(schema.TypeVerify):
					r.Warnings = append(r.Warnings, f)
				default:
					f.Refuses = e.Type == string(schema.TypeImplement) || e.Type == string(schema.TypeResearch)
					r.Misses = append(r.Misses, f)
				}
			}
		}
		for _, w := range env.Archive.Warnings(buildText(e)) {
			r.Warnings = append(r.Warnings, LintFinding{Entry: e.Name, Text: w})
		}
		for _, w := range sizeWarnings(e, claims, env) {
			r.Warnings = append(r.Warnings, LintFinding{Entry: e.Name, Text: w})
		}
	}
	return r
}

// ClaimMisses returns one line for every path, test pattern or flow id in body
// that env cannot find. Nothing counts as planned: a draft names existing things.
func ClaimMisses(body string, env LintEnv) []string {
	var out []string
	for _, c := range ExtractClaims(body, env.TopDirs) {
		if c.Kind == ClaimLineRef {
			continue
		}
		for _, p := range claimProblems(c, env) {
			out = append(out, p.text)
		}
	}
	return out
}

func buildText(e LintEntry) string {
	return schema.Section(e.Body, "What to build") + "\n" + schema.Section(e.Body, "Acceptance criteria")
}

// hasUnwrittenBlocker reports whether a transitive blocker of e still has the
// draft marker.
func hasUnwrittenBlocker(e LintEntry, byName map[string]LintEntry) bool {
	seen := map[string]bool{}
	var visit func(LintEntry) bool
	visit = func(x LintEntry) bool {
		for _, ref := range x.BlockedBy {
			if b, ok := byName[ref]; ok && !seen[ref] {
				seen[ref] = true
				if HasDraftMarker(b.Body) || visit(b) {
					return true
				}
			}
		}
		return false
	}
	return visit(e)
}

// plannedText is What to build and Acceptance criteria of e and of every
// transitive blocker that byName can resolve.
func plannedText(e LintEntry, byName map[string]LintEntry) string {
	var sb strings.Builder
	seen := map[string]bool{}
	var visit func(LintEntry)
	visit = func(x LintEntry) {
		fmt.Fprintln(&sb, buildText(x))
		for _, ref := range x.BlockedBy {
			if b, ok := byName[ref]; ok && !seen[ref] {
				seen[ref] = true
				visit(b)
			}
		}
	}
	seen[e.Name] = true
	visit(e)
	return sb.String()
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
	case ClaimHeading:
		return headingProblems(c, env)
	case ClaimBareFile:
		if env.Basenames == nil || len(env.Basenames[c.File]) > 0 {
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
			return []claimProblem{{c.Text + ": " + msg, func(s string) bool { return literal(s) || name(s) }}}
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
	path := claimpath.Resolve(env.Root, c.File)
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
		return []claimProblem{{claimpath.NoSuchFile(c.Text, c.File, env.Basenames), created(c.File)}}
	}
	if c.Kind == ClaimFileFunc && strings.HasSuffix(c.File, ".go") {
		if _, _, ok := FindGoDecl(data, c.Func); !ok {
			return []claimProblem{{c.Text + ": no such function in " + c.File, created(c.Func)}}
		}
	}
	return nil
}

// headingProblems checks that c.File has c.Text as a heading line outside code
// fences. A bare name means the root file, else the one file that has the name.
// A missing file is the path or bare-file claim's to report.
func headingProblems(c Claim, env LintEnv) []claimProblem {
	file := c.File
	if paths := env.Basenames[file]; len(paths) > 0 && !slices.Contains(paths, file) {
		if len(paths) > 1 {
			return []claimProblem{{fmt.Sprintf("%s: %d files are named %s: write the repo path", c.Text, len(paths), file), nil}}
		}
		file = paths[0]
	}
	data, err := os.ReadFile(claimpath.Resolve(env.Root, file))
	if err != nil {
		return nil
	}
	for fl := range fenceLines(string(data)) {
		if !fl.InFence && strings.TrimRight(fl.Text, " \t") == c.Text {
			return nil
		}
	}
	return []claimProblem{{c.Text + ": no such heading in " + file, created(c.Text)}}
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

// LoadBasenames maps every file name anywhere under root to the repo paths that
// have it.
func LoadBasenames(root string) map[string][]string {
	names := map[string][]string{}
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
		if rel, err := filepath.Rel(root, p); err == nil {
			names[d.Name()] = append(names[d.Name()], filepath.ToSlash(rel))
		}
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
	skipWalkDirs = map[string]bool{".git": true, "node_modules": true, ".worktrees": true, "vendor": true}

	// A flow's bold title starts with its number, sometimes after a file name;
	// every "N." inside it is a flow the entry holds.
	flowTitleRe  = regexp.MustCompile("\\*\\*(?:`[^`\n]+`:? )?(\\d+\\.(?:\\s[^*]*)?)\\*\\*")
	flowNumberRe = regexp.MustCompile(`\b(\d+)\.(?:\s|$)`)
	// Absorbed flows are listed in "(+63, 28)" or "(and 62. Name)", some of
	// them in a step line outside any title.
	flowAbsorbedRe     = regexp.MustCompile(`\((?:\+|and )\d+[^()]*\)`)
	flowAbsorbedItemRe = regexp.MustCompile(`(?:\(and |\(\+|\+|, )(\d+)\b`)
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

// LoadFlowCatalog returns the flow numbers in webui/e2e/CATALOG.md, or nil when
// the catalog does not exist.
func LoadFlowCatalog(root string) map[int]bool {
	data, err := os.ReadFile(filepath.Join(root, "webui", "e2e", "CATALOG.md"))
	if err != nil {
		return nil
	}
	text := string(data)
	flows := map[int]bool{}
	add := func(re *regexp.Regexp, s string) {
		for _, m := range re.FindAllStringSubmatch(s, -1) {
			n, _ := strconv.Atoi(m[1])
			flows[n] = true
		}
	}
	for _, m := range flowTitleRe.FindAllStringSubmatch(text, -1) {
		add(flowNumberRe, m[1])
	}
	// A code span such as `(+1 more)` quotes UI text, not a flow.
	for _, group := range flowAbsorbedRe.FindAllString(inlineSpanRe.ReplaceAllString(text, " "), -1) {
		add(flowAbsorbedItemRe, group)
	}
	return flows
}
