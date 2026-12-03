package ticketspec

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/tickets/schema"
)

// sizeSections are the sections that say which files a ticket will add to.
var sizeSections = []string{"Test seams", "Where to look"}

// sizeWarnings returns one line for every file or directory and declared size
// rule that an implement ticket names with too little room left.
func sizeWarnings(e LintEntry, claims []Claim, env LintEnv) []string {
	if env.SizeLimits == nil || e.Type != string(schema.TypeImplement) {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, c := range claims {
		if c.File == "" || !slices.Contains(sizeSections, c.Section) {
			continue
		}
		rel, ok := sizeTarget(c, env)
		if !ok {
			continue
		}
		info, err := os.Stat(filepath.Join(env.Root, filepath.FromSlash(rel)))
		isDir := err == nil && info.IsDir()
		isFile := err == nil && !isDir
		for i, rule := range env.SizeLimits.Rules {
			name, lines := rel, 0
			switch {
			case rule.Per == check.SizePerFile:
				if !isFile || !ruleMatches(rule, rel) {
					continue
				}
				lines = fileLines(env.Root, rel)
			case isDir:
				name, lines = rel+"/", dirLines(env.Root, rel, rule)
			case ruleMatches(rule, rel):
				dir := path.Dir(rel)
				name, lines = dir+"/", dirLines(env.Root, dir, rule)
			default:
				continue
			}
			headroom := rule.MaxLines - lines
			key := fmt.Sprintf("%d %s", i, name)
			if headroom >= env.SizeLimits.WarnBelow || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, fmt.Sprintf("size limit: %s has %d of %d lines, headroom %d (rule: %s): name another file or package",
				name, lines, rule.MaxLines, headroom, ruleText(rule)))
		}
	}
	return out
}

// sizeTarget is the repo path c names. ok is false for a path outside the repo
// and for a bare file name that does not pick one file.
func sizeTarget(c Claim, env LintEnv) (string, bool) {
	file := c.File
	// A command's `./check` arrives as `check`: a directory, not a bare name.
	if !c.InCommand && !strings.Contains(file, "/") && hasKnownExt(file) {
		paths := env.Basenames[file]
		if len(paths) != 1 {
			return "", false
		}
		file = paths[0]
	}
	abs := filepath.FromSlash(file)
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(env.Root, abs)
	}
	rel, err := filepath.Rel(env.Root, abs)
	if err != nil || !filepath.IsLocal(rel) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

func ruleMatches(r check.SizeRule, rel string) bool {
	matches := func(glob string) bool { return check.MatchGlob(glob, rel) }
	return slices.ContainsFunc(r.Files, matches) && !slices.ContainsFunc(r.Exclude, matches)
}

// fileLines counts every line, as sizeguard does; an unreadable file has none.
func fileLines(root, rel string) int {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return 0
	}
	n := strings.Count(string(data), "\n")
	if len(data) > 0 && data[len(data)-1] != '\n' {
		n++
	}
	return n
}

// dirLines totals the files directly in dir that r matches.
func dirLines(root, dir string, r check.SizeRule) int {
	entries, _ := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
	total := 0
	for _, e := range entries {
		if rel := path.Join(dir, e.Name()); !e.IsDir() && ruleMatches(r, rel) {
			total += fileLines(root, rel)
		}
	}
	return total
}

func ruleText(r check.SizeRule) string {
	text := "per " + r.Per + " " + strings.Join(r.Files, ", ")
	if len(r.Exclude) > 0 {
		text += ", exclude " + strings.Join(r.Exclude, ", ")
	}
	return text
}
