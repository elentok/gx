package check

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

// fallbackReason is why an affected run runs the test kind's full command, or
// empty when the kind has an affected command. The only affected default is
// Go's, which a module at the root gets; its `go list` graph runs here, so a
// graph that cannot be read never ends in a changed-packages-only run. A custom
// changed command is named apart: it cannot see dependents.
// file is the changed file that caused it, empty when no file did.
func fallbackReason(c Command, root string, files, env []string) (reason, file string) {
	if r, f := fileFallbackReason(c, root, files); r != "" {
		return r, f
	}
	switch {
	case c.Affected != "":
		return "", ""
	case c.Changed != "":
		return "custom changed command and no affected command", ""
	case fileExists(filepath.Join(root, "go.mod")):
		if len(files) > 0 {
			if _, err := goPackages(root, env, c.GoTags); err != nil {
				return "go list failed: " + err.Error(), ""
			}
		}
		return "", ""
	case changesVitestPackage(root, files):
		return "", ""
	}
	return "no affected command", ""
}

// affectedSummary is the `affected:` line of an --affected run.
func affectedSummary(testRuns bool, fallback string, picked []string, binaryRuns [][]string) string {
	for _, argv := range binaryRuns {
		picked = append(slices.Clone(picked), "["+strings.Join(argv, " ")+"]")
	}
	switch {
	case fallback != "":
		return "affected: fell back to the full test command (" + fallback + ")"
	case !testRuns:
		return "affected: no test run"
	case len(picked) > 0:
		return "affected: picked " + strings.Join(picked, " ")
	}
	return "affected: ran the affected test command"
}

// fileFallbackReason names the changed file and the rule that makes an
// --affected run run the full test command, or is empty. The defaults are
// go.mod, go.sum, the check config files and the script the full command runs;
// the config's fallback globs come after them. testutil/ is not on the list.
func fileFallbackReason(c Command, root string, files []string) (reason, file string) {
	script := fullScript(c.Full, root)
	for _, f := range files {
		switch {
		case f == "go.mod" || f == "go.sum":
			return fmt.Sprintf("%s changed (default fallback file)", f), f
		case f == MainConfigPath || f == LegacyChecksPath:
			return fmt.Sprintf("%s changed (the check config file)", f), f
		case script != "" && f == script:
			return fmt.Sprintf("%s changed (the script the full command runs)", f), f
		}
		for _, g := range c.Fallback {
			if MatchGlob(g, f) {
				return fmt.Sprintf("%s changed (matches fallback glob %q)", f, g), f
			}
		}
	}
	return "", ""
}

// fullScript is the repo-relative file the full command runs: its first word
// that is not a VAR=value word and names a file in the repo. Empty when none.
func fullScript(full, root string) string {
	for _, w := range strings.Fields(full) {
		if k, _, ok := strings.Cut(w, "="); ok && k != "" && !strings.ContainsAny(k, "/.") {
			continue
		}
		w = strings.TrimPrefix(filepath.ToSlash(filepath.Clean(w)), "./")
		if fileExists(filepath.Join(root, w)) {
			return w
		}
		return ""
	}
	return ""
}

// mappedPackages are the extra packages the config's affected-map adds for the
// changed files, sorted and without duplicates.
func mappedPackages(m map[string][]string, files []string) []string {
	set := map[string]bool{}
	for _, glob := range slices.Sorted(maps.Keys(m)) {
		if slices.ContainsFunc(files, func(f string) bool { return MatchGlob(glob, f) }) {
			for _, p := range m[glob] {
				set[goArg(strings.TrimPrefix(filepath.ToSlash(filepath.Clean(p)), "./"))] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(set))
}
