package ticketsreview

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/skills"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/slicelookup"
	sliceslist "github.com/elentok/gx/tickets/slices"
)

// These cap each bundle file so a reviewer reads it in one Read, which refuses or
// cuts a file that is too large. A diff chunk sits well under the size at which a
// Read was seen to cut; a ticket digest is prose and keeps the larger cap, because
// each digest starts one Spec reviewer.
const (
	reviewDiffMaxBytes   = 32 * 1024
	reviewDigestMaxBytes = 50 * 1024
	reviewBundleMaxLines = 1999
)

// Review areas, in the order their files are written.
const (
	areaGo    = "go"
	areaTests = "tests"
	areaWeb   = "web"
	areaDocs  = "docs"
	areaOther = "other"
)

var reviewAreas = []string{areaGo, areaTests, areaWeb, areaDocs, areaOther}

// reviewExcluded names why a changed file stays out of every diff file, or "".
func reviewExcluded(file string) string {
	base := path.Base(file)
	switch {
	case strings.HasSuffix(base, ".lock"), base == "pnpm-lock.yaml", base == "package-lock.json",
		base == "yarn.lock", base == "go.sum":
		return "lockfile"
	case strings.Contains("/"+file, "/testdata/"), strings.Contains("/"+file, "/fixtures/"):
		return "fixture"
	}
	return ""
}

// reviewArea picks the area whose reviewer owns file.
func reviewArea(file string) string {
	base := path.Base(file)
	switch {
	case strings.HasSuffix(base, ".md"), strings.HasPrefix(file, "docs/"), strings.HasPrefix(file, "skills/"):
		return areaDocs
	case strings.HasSuffix(base, "_test.go"), strings.Contains(base, ".test."), strings.HasSuffix(base, ".e2e.ts"):
		return areaTests
	case strings.HasPrefix(file, "webui/"):
		return areaWeb
	case strings.HasSuffix(base, ".go"):
		return areaGo
	}
	return areaOther
}

// reviewFile is one changed file's place in the bundle.
type reviewFile struct {
	Name    string
	Area    string
	Reason  string // set when excluded
	MovedTo string // set on a move's old path, whose diff is under the new one
	Parts   []string
}

type diffChunk struct {
	prefix string
	area   string
	body   strings.Builder
	n      int
}

func (c *diffChunk) file() string { return fmt.Sprintf("%s-%s-%d.diff", c.prefix, c.area, c.n) }

// reviewTrunk names the branch the review diff is taken against: the repo's
// default branch, then main, then master, whichever exists locally.
func reviewTrunk(root string) string {
	def := git.RemoteDefaultBranch(root)
	for _, b := range []string{def, "main", "master"} {
		if _, err := git.RevParse(root, "refs/heads/"+b); err == nil {
			return b
		}
	}
	return def
}

// reviewData is everything the bundle is built from, read from git and the epic.
type reviewData struct {
	root         string
	env          []string
	address      string
	base         string
	commits      string
	spec         string
	skills       []string
	epic         tickets.Epic
	rangeCommits []rangeCommit     // oldest first
	committed    map[string]bool   // ticket ids a commit in the range names
	changed      []string          // sorted; both paths of a move
	moves        map[string]string // old path -> new path
	diffs        map[string]string // changed name -> its diff; a move's is under the new path
	slice        sliceslist.Entry  // zero unless the epic is a Slice
}

// reviewOutput describes the files the write step put in the bundle.
type reviewOutput struct {
	files      []reviewFile
	written    []string // "<diff file> (<n> bytes, <n> lines)"
	digests    []string // "<digest file>: <first> to <last>, <n> tickets"
	ranges     []string // "range <n> (<digest file>): <diff files>"
	lineCounts []string // "<label>:\nwc -l <absolute diff files>"
	tickets    int      // code-changing tickets across the digests
}

func runTicketsReviewBundle(d Deps, cwd, arg, outDir string, w io.Writer) error {
	data, err := loadReviewBundle(d, cwd, arg)
	if err != nil {
		return err
	}
	out, err := writeReviewBundle(outDir, data)
	if err != nil {
		return err
	}
	return renderReviewBundle(outDir, data, out, w)
}

func loadReviewBundle(d Deps, cwd, arg string) (reviewData, error) {
	var none reviewData
	projectDir, project, name, err := tickets.ResolveEpicTarget(d.Dirs(), cwd, arg)
	if err != nil {
		return none, err
	}
	root, err := git.Toplevel(cwd)
	if err != nil {
		return none, err
	}
	env := d.Env.Env
	trunk := reviewTrunk(root)
	base, err := git.MergeBase(root, trunk, "HEAD")
	if err != nil || base == "" {
		return none, fmt.Errorf("cannot resolve the merge-base of %s and HEAD: %v", trunk, err)
	}
	epics, err := tickets.Load(projectDir)
	if err != nil {
		return none, err
	}
	i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == name })
	if i < 0 {
		return none, &tickets.AddressError{Code: tickets.CodeUnknownEpic, Msg: fmt.Sprintf("no epic %q in project %q", name, project)}
	}
	// A stacked epic (ADR 0055) is reviewed from its starting point.
	point, err := merge.ProjectStartingPoint(projectDir, root, "HEAD", &epics[i])
	if err != nil {
		return none, err
	}
	base = cmp.Or(point, base)
	changed, moves, err := changedFiles(root, env, base+"...HEAD")
	if err != nil {
		return none, err
	}
	if len(changed) == 0 {
		return none, fmt.Errorf("empty diff: nothing changed since %s", base)
	}
	sort.Strings(changed)
	commits, _, err := git.Run(root, env, "log", base+"..HEAD", "--oneline")
	if err != nil {
		return none, err
	}

	raw, _, err := git.RunRaw(root, env, append(patchArgs("diff"), base+"...HEAD")...)
	if err != nil {
		return none, err
	}
	diffs, err := splitReviewDiff(string(raw), changed)
	if err != nil {
		return none, err
	}

	commitList, committed, err := rangeCommits(root, env, base, epics[i])
	if err != nil {
		return none, err
	}

	// A lookup error fails the command: a dropped section would widen the review in silence.
	_, slice, _, err := slicelookup.EntryOf(projectDir, name)
	if err != nil {
		return none, err
	}

	return reviewData{
		slice:        slice,
		root:         root,
		env:          env,
		rangeCommits: commitList,
		committed:    committed,
		address:      project + ":" + name,
		base:         base,
		commits:      strings.TrimSpace(commits),
		spec:         reviewSpec(root, name, filepath.Join(projectDir, name)),
		skills:       reviewSkillPaths(d, root),
		epic:         epics[i],
		changed:      changed,
		moves:        moves,
		diffs:        diffs,
	}, nil
}

// writeReviewBundle writes the diff files, whole and per range, the ticket
// digests, deviations.md and late-tickets.md.
func writeReviewBundle(outDir string, data reviewData) (reviewOutput, error) {
	var none reviewOutput
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return none, err
	}
	write := func(name, body string) error {
		return os.WriteFile(filepath.Join(outDir, name), []byte(body), 0o644)
	}
	// The wc lines hold absolute paths, so they run from any directory.
	absDir, err := filepath.Abs(outDir)
	if err != nil {
		return none, err
	}
	files := reviewFiles(data)
	var reviewed []string
	for _, f := range files {
		if f.Reason == "" && f.MovedTo == "" {
			reviewed = append(reviewed, f.Name)
		}
	}
	chunks := reviewDiffs("diff", files, data.diffs)
	out := reviewOutput{files: files}
	var whole []string
	for _, c := range chunks {
		body := c.body.String()
		if err := write(c.file(), body); err != nil {
			return none, err
		}
		whole = append(whole, c.file())
		out.written = append(out.written, fmt.Sprintf("%s (%d bytes, %d lines)", c.file(), len(body), strings.Count(body, "\n")))
	}
	out.lineCounts = appendLineCount(out.lineCounts, "whole diff", absDir, whole)
	digests := reviewDigests(data.address, data.epic, data.committed)
	ranges, err := rangeDiffs(data, reviewed, digests)
	if err != nil {
		return none, err
	}
	for i, d := range digests {
		name := fmt.Sprintf("tickets-%d.md", i+1)
		if err := write(name, d.body.String()); err != nil {
			return none, err
		}
		out.digests = append(out.digests, fmt.Sprintf("- %s: %s to %s, %d tickets", name, d.first, d.last, len(d.ids)))
		out.tickets += len(d.ids)

		var inRange []reviewFile
		for _, name := range slices.Sorted(maps.Keys(ranges[i])) {
			inRange = append(inRange, reviewFile{Name: name, Area: reviewArea(name)})
		}
		rangeChunks := reviewDiffs(fmt.Sprintf("range-%d", i+1), inRange, ranges[i])
		var parts []string
		for _, c := range rangeChunks {
			if err := write(c.file(), c.body.String()); err != nil {
				return none, err
			}
			parts = append(parts, c.file())
		}
		out.ranges = append(out.ranges, fmt.Sprintf("- range %d (%s): %s", i+1, name, cmp.Or(strings.Join(parts, ", "), "no diff file")))
		out.lineCounts = appendLineCount(out.lineCounts, fmt.Sprintf("range %d (%s)", i+1, name), absDir, parts)
	}
	if err := write("deviations.md", reviewDeviations(data.address, data.epic)); err != nil {
		return none, err
	}
	if err := write("late-tickets.md", reviewLateTickets(data.address, data.epic)); err != nil {
		return none, err
	}
	if err := write("rules.md", reviewRules); err != nil {
		return none, err
	}
	return out, nil
}

// appendLineCount adds a `wc -l` command over files in dir, so a reader copies
// real file names instead of shortening them to a range.
func appendLineCount(counts []string, label, dir string, files []string) []string {
	if len(files) == 0 {
		return counts
	}
	cmd := "wc -l"
	for _, f := range files {
		cmd += " " + filepath.Join(dir, f)
	}
	return append(counts, label+":\n"+cmd)
}

// sliceStoriesSection tells a reviewer which part of the spec the Slice owns, so
// a later Slice's work is not reported as missing.
func sliceStoriesSection(e sliceslist.Entry) string {
	if e.WholeSpec() {
		return ""
	}
	body := fmt.Sprintf("This Slice's own user stories: %s. Only these must be complete.", strings.Join(e.Stories, ", "))
	if e.Refactor {
		body = "This Slice is a pure refactor with no user stories of its own. It delivers: " + e.Delivers
	}
	return "## Slice stories\n\n" + body + "\n\n"
}

// renderReviewBundle writes index.md and prints the summary to w.
func renderReviewBundle(outDir string, data reviewData, out reviewOutput, w io.Writer) error {
	skills := strings.Join(data.skills, "\n")
	var idx strings.Builder
	fmt.Fprintf(&idx, "# Review bundle for %s\n\nmerge-base: %s\nspec: %s\n\n%s## Commits\n\n%s\n\n## Review skills\n\n%s\n\n## Files\n\n",
		data.address, data.base, data.spec, sliceStoriesSection(data.slice), data.commits, skills)
	for _, f := range out.files {
		switch {
		case f.MovedTo != "":
			fmt.Fprintf(&idx, "- %s: moved to %s\n", f.Name, f.MovedTo)
		case f.Reason != "":
			fmt.Fprintf(&idx, "- %s: excluded (%s)\n", f.Name, f.Reason)
		default:
			fmt.Fprintf(&idx, "- %s: %s, %s\n", f.Name, f.Area, strings.Join(f.Parts, ", "))
		}
	}
	leftOut := " none"
	if lines := leftOutLines(data.address, data.epic, data.committed); len(lines) > 0 {
		leftOut = "\n" + strings.Join(lines, "\n")
	}
	fmt.Fprintf(&idx, "\n## Diff files\n\n%s\n\n## Range diff files\n\n%s\n\n## Line counts\n\n%s\n\n## Ticket digests\n\nCode-changing tickets (M): %d\n%s\n\nTickets with no commit, left out of M:%s\n\nSpec deviations and tickets filed after the code-review ticket: deviations.md\nTickets filed after the code-review ticket, without deviations: late-tickets.md\n\n## Shared reviewer rules\n\nRead rules.md first and follow it.\n",
		strings.Join(out.written, "\n"), cmp.Or(strings.Join(out.ranges, "\n"), "none"), cmp.Or(strings.Join(out.lineCounts, "\n\n"), "none"), out.tickets, strings.Join(out.digests, "\n"), leftOut)
	if err := os.WriteFile(filepath.Join(outDir, "index.md"), []byte(idx.String()), 0o644); err != nil {
		return err
	}

	commitCount := 0
	for range strings.Lines(data.commits) {
		commitCount++
	}
	fmt.Fprintf(w, "bundle: %s\nindex: %s\nspec: %s\nmerge-base: %s\ncommits: %d\nreview skills:\n%s\nrules: %s\n",
		outDir, filepath.Join(outDir, "index.md"), data.spec, data.base, commitCount, skills, filepath.Join(outDir, "rules.md"))
	return nil
}

// reviewFiles places each changed path in the bundle. A move is excluded only
// when both of its paths are, so no edit hides behind a move into a fixture
// folder. A spec the epic adds as a new file is excluded too: reviewers read it
// by path.
func reviewFiles(data reviewData) []reviewFile {
	movedFrom := map[string]string{}
	for from, to := range data.moves {
		movedFrom[to] = from
	}
	var files []reviewFile
	for _, name := range data.changed {
		f := reviewFile{Name: name, Area: reviewArea(name), Reason: reviewExcluded(name), MovedTo: data.moves[name]}
		if from, moved := movedFrom[name]; moved && reviewExcluded(from) == "" {
			f.Reason = ""
		}
		if f.Reason == "" && name == data.spec && strings.Contains(data.diffs[name], "\nnew file mode ") {
			f.Reason = "spec"
		}
		files = append(files, f)
	}
	return files
}

// reviewDiffs packs each reviewed file's diff pieces into per-area chunks that
// are each safe to read in one Read, and records them in the file's Parts.
// prefix starts every chunk's file name.
func reviewDiffs(prefix string, files []reviewFile, diffs map[string]string) []*diffChunk {
	byArea := map[string][]*diffChunk{}
	add := func(f *reviewFile, piece string) {
		list := byArea[f.Area]
		if len(list) == 0 || !fitsChunk(list[len(list)-1].body.String(), piece) {
			list = append(list, &diffChunk{prefix: prefix, area: f.Area, n: len(list) + 1})
			byArea[f.Area] = list
		}
		c := list[len(list)-1]
		c.body.WriteString(piece)
		if !slices.Contains(f.Parts, c.file()) {
			f.Parts = append(f.Parts, c.file())
		}
	}
	for i := range files {
		f := &files[i]
		if f.Reason == "" && f.MovedTo == "" {
			for _, piece := range reviewPieces(diffs[f.Name]) {
				add(f, piece)
			}
		}
	}
	var chunks []*diffChunk
	for _, area := range reviewAreas {
		chunks = append(chunks, byArea[area]...)
	}
	return chunks
}

// fitsChunk reports whether texts together fit one diff chunk. Each text ends in
// a newline.
func fitsChunk(texts ...string) bool {
	return fitsWithin(reviewDiffMaxBytes, texts...)
}

// fitsWithin reports whether texts together stay within maxBytes and the line cap.
func fitsWithin(maxBytes int, texts ...string) bool {
	size, lines := 0, 0
	for _, t := range texts {
		size += len(t)
		lines += strings.Count(t, "\n")
	}
	return size <= maxBytes && lines <= reviewBundleMaxLines
}

// reviewPieces keeps one file's diff whole when it fits a chunk. Otherwise it
// cuts it into pieces that each fit and can be read alone.
func reviewPieces(diff string) []string {
	if fitsChunk(diff) {
		return []string{diff}
	}
	var out []string
	// A file turned into a symlink has two parts, each with its own header.
	for _, part := range splitBeforeLines(diff, "diff --git ") {
		out = append(out, splitDiffPart(part)...)
	}
	return out
}

// splitDiffPart cuts one headed diff at hunk boundaries, repeating the header on
// every piece. A hunk too big for one piece is cut between lines, repeating its
// "@@" line too.
func splitDiffPart(part string) []string {
	if fitsChunk(part) {
		return []string{part}
	}
	blocks := splitBeforeLines(part, "@@")
	header := blocks[0]
	var out []string
	piece := header
	startPiece := func(head string) {
		// A piece that is still only the header holds nothing to keep.
		if piece != header {
			out = append(out, piece)
		}
		piece = head
	}
	for _, hunk := range blocks[1:] {
		if fitsChunk(piece, hunk) {
			piece += hunk
			continue
		}
		if fitsChunk(header, hunk) {
			startPiece(header + hunk)
			continue
		}
		at, body, _ := strings.Cut(hunk, "\n")
		head := header + at + "\n"
		startPiece(head)
		for line := range strings.Lines(body) {
			if !fitsChunk(piece, line) && piece != head {
				startPiece(head)
			}
			// Only a line that cannot fit under the repeated headers is cut.
			for !fitsChunk(piece, line) {
				cut := runeCut(line, reviewDiffMaxBytes-len(piece)-len("\n"))
				piece += line[:cut] + "\n"
				line = line[cut:]
				startPiece(head)
			}
			piece += line
		}
	}
	return append(out, piece)
}

// splitBeforeLines cuts text before every line that starts with prefix.
func splitBeforeLines(text, prefix string) []string {
	var out []string
	start, at := 0, 0
	for line := range strings.Lines(text) {
		if at > start && strings.HasPrefix(line, prefix) {
			out = append(out, text[start:at])
			start = at
		}
		at += len(line)
	}
	return append(out, text[start:])
}

// runeCut is the largest cut of s at or under limit that splits no UTF-8 rune.
func runeCut(s string, limit int) int {
	for cut := limit; cut > limit-utf8.UTFMax; cut-- {
		if utf8.RuneStart(s[cut]) {
			return cut
		}
	}
	return limit // not UTF-8
}

// reviewSpec names the first spec that exists, or says the ticket bodies stand
// in for it.
func reviewSpec(root, epic, epicDir string) string {
	candidates := []string{filepath.Join(root, "docs", "specs", epic+".md")}
	if design, ok, _ := slicelookup.DesignOf(filepath.Dir(epicDir), epic); ok { // an unreadable project reads as no Design
		candidates = append(candidates, filepath.Join(root, "docs", "specs", design+".md"))
	}
	candidates = append(candidates, filepath.Join(epicDir, "spec.md"))
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			if rel, err := filepath.Rel(root, c); err == nil && !strings.HasPrefix(rel, "..") {
				return rel
			}
			return c
		}
	}
	return "none: the epic's ticket bodies are the spec"
}

// reviewSkillPaths lists each configured review skill with the first SKILL.md
// found in the repo, then the agents' user skill roots, or "unresolved" and
// every path tried. gx-code-review has no lookup of its own and relies on it.
func reviewSkillPaths(d Deps, root string) []string {
	names := config.DefaultSkillsConfig().CodeReview
	if d.LoadConfig != nil {
		if cfg, err := d.LoadConfig(); err == nil && len(cfg.Skills.CodeReview) > 0 {
			names = cfg.Skills.CodeReview
		}
	}
	roots := []string{filepath.Join(root, "skills")}
	if home, err := d.Dirs().Home(); err == nil {
		roots = append(roots, skills.ClaudeSkillsRoot(home), skills.CodexSkillsRoot(home))
	}
	out := make([]string, 0, len(names))
	for _, n := range names {
		out = append(out, fmt.Sprintf("- %s: %s", n, resolveSkill(roots, n)))
	}
	return out
}

func resolveSkill(roots []string, name string) string {
	tried := make([]string, 0, len(roots))
	for _, r := range roots {
		p := filepath.Join(r, name, "SKILL.md")
		if _, err := os.Stat(p); err == nil {
			return p
		}
		tried = append(tried, p)
	}
	return fmt.Sprintf("unresolved (tried %s)", strings.Join(tried, ", "))
}

// reviewDeviations writes the epic's Spec deviations once, then the late
// tickets.
func reviewDeviations(address string, e tickets.Epic) string {
	var dev strings.Builder
	for _, tk := range e.Tickets {
		if tk.Type == string(schema.TypeCodeReview) {
			continue
		}
		if sec := schema.Section(tk.Body, "Spec deviations"); sec != "" {
			for line := range strings.SplitSeq(sec, "\n") {
				if strings.TrimSpace(line) != "" {
					fmt.Fprintf(&dev, "%s/%s: %s\n", address, tk.Identifier, strings.TrimSpace(line))
				}
			}
		}
	}
	return "# Known spec deviations\n\n" + cmp.Or(dev.String(), "none\n") + "\n" + reviewLateTickets(address, e)
}

// reviewLateTickets lists the tickets filed after the code-review ticket (higher
// number), so the spec axis does not flag them as scope creep.
func reviewLateTickets(address string, e tickets.Epic) string {
	reviewNum := -1
	for _, tk := range e.Tickets {
		if tk.Type == string(schema.TypeCodeReview) && (reviewNum < 0 || tk.Number < reviewNum) {
			reviewNum = tk.Number
		}
	}
	var late strings.Builder
	for _, tk := range e.Tickets {
		if tk.Type != string(schema.TypeCodeReview) && reviewNum >= 0 && tk.Number > reviewNum {
			fmt.Fprintf(&late, "- %s/%s %s (%s)\n", address, tk.Identifier, tk.Title, tk.Status)
		}
	}
	return "# Tickets filed after the code-review ticket\n\nThese are follow-ups of the review, not scope creep.\n\n" + cmp.Or(late.String(), "none\n")
}
