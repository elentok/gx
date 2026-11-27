package ticketsflow

import (
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/spf13/cobra"
)

// reviewBundleMaxBytes caps each diff file so a reviewer reads it in one Read.
const reviewBundleMaxBytes = 100 * 1024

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
	Name   string
	Area   string
	Reason string // set when excluded
	Parts  []string
}

type diffChunk struct {
	area string
	body strings.Builder
	n    int
}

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
	address string
	base    string
	commits string
	spec    string
	skills  []string
	epic    tickets.Epic
	changed []string          // sorted
	diffs   map[string]string // changed name -> its diff
}

// reviewOutput describes the files the write step put in the bundle.
type reviewOutput struct {
	files   []reviewFile
	written []string // "<diff file> (<n> bytes)"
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
	projectDir, project, name, err := resolveEpicTarget(d.dirs(), cwd, arg)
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
	// --no-renames: a rename is reviewed as a delete and an add, each in its
	// own area, and every diff header names one path twice.
	names, _, err := git.RunRaw(root, env, "diff", "--name-only", "-z", "--no-renames", base+"...HEAD")
	if err != nil {
		return none, err
	}
	changed := strings.FieldsFunc(string(names), func(r rune) bool { return r == 0 })
	if len(changed) == 0 {
		return none, fmt.Errorf("empty diff: nothing changed since %s", base)
	}
	sort.Strings(changed)
	commits, _, err := git.Run(root, env, "log", base+"..HEAD", "--oneline")
	if err != nil {
		return none, err
	}

	epics, err := tickets.Load(projectDir)
	if err != nil {
		return none, err
	}
	i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == name })
	if i < 0 {
		return none, &tickets.AddressError{Code: tickets.CodeUnknownEpic, Msg: fmt.Sprintf("no epic %q in project %q", name, project)}
	}

	// The flags pin the output splitReviewDiff parses against user git config.
	raw, _, err := git.RunRaw(root, env, "-c", "core.quotepath=off", "diff", "--no-renames", "--no-color",
		"--no-ext-diff", "--submodule=short", "--src-prefix=a/", "--dst-prefix=b/", base+"...HEAD")
	if err != nil {
		return none, err
	}
	diffs, err := splitReviewDiff(string(raw), changed)
	if err != nil {
		return none, err
	}

	return reviewData{
		address: project + ":" + name,
		base:    base,
		commits: strings.TrimSpace(commits),
		spec:    reviewSpec(root, name, filepath.Join(projectDir, name)),
		skills:  reviewSkillPaths(d, root),
		epic:    epics[i],
		changed: changed,
		diffs:   diffs,
	}, nil
}

// splitReviewDiff cuts one multi-file diff into the text of each listed name.
// A name can own several parts (a file turned into a symlink).
func splitReviewDiff(raw string, names []string) (map[string]string, error) {
	const marker = "diff --git "
	headers := make(map[string]string, len(names))
	for _, n := range names {
		headers["a/"+n+" b/"+n] = n
	}
	out := make(map[string]string, len(names))
	for raw != "" {
		part := raw
		if i := strings.Index(raw, "\n"+marker); i >= 0 {
			part = raw[:i+1]
		}
		raw = raw[len(part):]
		header, _, _ := strings.Cut(part, "\n")
		rest, ok := strings.CutPrefix(header, marker)
		name, listed := headers[rest]
		// Git C-quotes a path holding a quote, backslash or control character.
		if quoted, err := strconv.QuotedPrefix(rest); err == nil {
			if path, err := strconv.Unquote(quoted); err == nil {
				path = strings.TrimPrefix(path, "a/")
				name, listed = headers["a/"+path+" b/"+path]
			}
		}
		if !ok || !listed {
			return nil, fmt.Errorf("diff part %q matches no changed file", header)
		}
		out[name] += part
	}
	return out, nil
}

// writeReviewBundle writes the diff files and deviations.md.
func writeReviewBundle(outDir string, data reviewData) (reviewOutput, error) {
	var none reviewOutput
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return none, err
	}
	files, chunks := reviewDiffs(data.changed, data.diffs)
	out := reviewOutput{files: files}
	for _, c := range chunks {
		file := fmt.Sprintf("diff-%s-%d.diff", c.area, c.n)
		if err := os.WriteFile(filepath.Join(outDir, file), []byte(c.body.String()), 0o644); err != nil {
			return none, err
		}
		out.written = append(out.written, fmt.Sprintf("%s (%d bytes)", file, c.body.Len()))
	}
	if err := os.WriteFile(filepath.Join(outDir, "deviations.md"), []byte(reviewDeviations(data.address, data.epic)), 0o644); err != nil {
		return none, err
	}
	return out, nil
}

// renderReviewBundle writes index.md and prints the summary to w.
func renderReviewBundle(outDir string, data reviewData, out reviewOutput, w io.Writer) error {
	skills := strings.Join(data.skills, "\n")
	var idx strings.Builder
	fmt.Fprintf(&idx, "# Review bundle for %s\n\nmerge-base: %s\nspec: %s\n\n## Commits\n\n%s\n\n## Review skills\n\n%s\n\n## Files\n\n",
		data.address, data.base, data.spec, data.commits, skills)
	for _, f := range out.files {
		switch {
		case f.Reason != "":
			fmt.Fprintf(&idx, "- %s: excluded (%s)\n", f.Name, f.Reason)
		default:
			fmt.Fprintf(&idx, "- %s: %s, %s\n", f.Name, f.Area, strings.Join(f.Parts, ", "))
		}
	}
	fmt.Fprintf(&idx, "\n## Diff files\n\n%s\n\nSpec deviations and tickets filed after the code-review ticket: deviations.md\n", strings.Join(out.written, "\n"))
	if err := os.WriteFile(filepath.Join(outDir, "index.md"), []byte(idx.String()), 0o644); err != nil {
		return err
	}

	fmt.Fprintf(w, "merge-base: %s\nspec: %s\ncommits:\n%s\nreview skills:\n%s\nbundle: %s\nindex: %s\n",
		data.base, data.spec, data.commits, skills, outDir, filepath.Join(outDir, "index.md"))
	return nil
}

// reviewDiffs packs each reviewed file's diff into chunks of at most
// reviewBundleMaxBytes per area. A single oversized file is cut into several
// chunks.
func reviewDiffs(changed []string, diffs map[string]string) ([]reviewFile, []*diffChunk) {
	var files []reviewFile
	byArea := map[string][]*diffChunk{}
	add := func(f *reviewFile, text string) {
		list := byArea[f.Area]
		for len(text) > 0 {
			if len(list) == 0 || list[len(list)-1].body.Len() >= reviewBundleMaxBytes {
				list = append(list, &diffChunk{area: f.Area, n: len(list) + 1})
			}
			c := list[len(list)-1]
			room := reviewBundleMaxBytes - c.body.Len()
			if len(text) > room && c.body.Len() > 0 && len(text) <= reviewBundleMaxBytes {
				// Keep a file whole when it fits in a fresh chunk.
				list = append(list, &diffChunk{area: f.Area, n: len(list) + 1})
				c = list[len(list)-1]
				room = reviewBundleMaxBytes
			}
			cut := min(room, len(text))
			c.body.WriteString(text[:cut])
			text = text[cut:]
			if !slices.Contains(f.Parts, fmt.Sprintf("diff-%s-%d.diff", f.Area, c.n)) {
				f.Parts = append(f.Parts, fmt.Sprintf("diff-%s-%d.diff", f.Area, c.n))
			}
		}
		byArea[f.Area] = list
	}
	for _, name := range changed {
		f := reviewFile{Name: name, Area: reviewArea(name), Reason: reviewExcluded(name)}
		if f.Reason == "" {
			add(&f, strings.TrimRight(diffs[name], "\r\n")+"\n")
		}
		files = append(files, f)
	}
	var chunks []*diffChunk
	for _, area := range reviewAreas {
		chunks = append(chunks, byArea[area]...)
	}
	return files, chunks
}

// reviewSpec names the first spec that exists, or says the ticket bodies stand
// in for it.
func reviewSpec(root, epic, epicDir string) string {
	candidates := []string{filepath.Join(root, "docs", "specs", epic+".md")}
	if trimmed, ok := strings.CutSuffix(epic, tickets.ImplEpicSuffix); ok {
		candidates = append(candidates, filepath.Join(root, "docs", "specs", trimmed+".md"))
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

// reviewSkillPaths lists each configured review skill with its SKILL.md path
// from the repo, or "unresolved".
func reviewSkillPaths(d Deps, root string) []string {
	names := config.DefaultSkillsConfig().CodeReview
	if d.LoadConfig != nil {
		if cfg, err := d.LoadConfig(); err == nil && len(cfg.Skills.CodeReview) > 0 {
			names = cfg.Skills.CodeReview
		}
	}
	out := make([]string, 0, len(names))
	for _, n := range names {
		p := filepath.Join(root, "skills", n, "SKILL.md")
		if _, err := os.Stat(p); err != nil {
			p = "unresolved"
		}
		out = append(out, fmt.Sprintf("- %s: %s", n, p))
	}
	return out
}

// reviewDeviations writes the epic's Spec deviations once, then the tickets
// filed after the code-review ticket (higher number), so the spec axis does
// not flag them as scope creep.
func reviewDeviations(address string, e tickets.Epic) string {
	reviewNum := -1
	for _, tk := range e.Tickets {
		if tk.Type == string(schema.TypeCodeReview) && (reviewNum < 0 || tk.Number < reviewNum) {
			reviewNum = tk.Number
		}
	}
	var dev, late strings.Builder
	for _, tk := range e.Tickets {
		if tk.Type == string(schema.TypeCodeReview) {
			continue
		}
		addr := fmt.Sprintf("%s/%s", address, tk.Identifier)
		if sec := schema.Section(tk.Body, "Spec deviations"); sec != "" {
			for line := range strings.SplitSeq(sec, "\n") {
				if strings.TrimSpace(line) != "" {
					fmt.Fprintf(&dev, "%s: %s\n", addr, strings.TrimSpace(line))
				}
			}
		}
		if reviewNum >= 0 && tk.Number > reviewNum {
			fmt.Fprintf(&late, "- %s %s\n", addr, tk.Title)
		}
	}
	none := func(s string) string {
		if s == "" {
			return "none\n"
		}
		return s
	}
	return "# Known spec deviations\n\n" + none(dev.String()) +
		"\n# Tickets filed after the code-review ticket\n\nThese are follow-ups of the review, not scope creep.\n\n" + none(late.String())
}

func newTicketsReviewBundleCmd(d Deps) *cobra.Command {
	var outDir string
	cmd := &cobra.Command{
		Use:   "review-bundle <project:epic>",
		Short: "write the code-review inputs (per-area diffs, index, spec deviations) into a directory",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cwd, err := d.Getwd()
			if err != nil {
				return err
			}
			if outDir == "" {
				if outDir, err = os.MkdirTemp("", "review-bundle-"); err != nil {
					return err
				}
			}
			return runTicketsReviewBundle(d, cwd, args[0], outDir, c.OutOrStdout())
		},
	}
	cmd.Flags().StringVar(&outDir, "out", "", "directory to write the bundle into (default: a new temp directory)")
	return cmd
}
