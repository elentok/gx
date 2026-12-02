// Package repofiles lists the repo's source files for the repo-wide guard tests.
package repofiles

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// List returns the repo-relative paths matching pathspec, tracked or not, so a
// new file is scanned before its first `git add`. Ignored files are left out.
// Guard tests run from their package directory, hence the `..`.
//
// Go's test cache does not see what a git subprocess prints, so List also reads
// the directory of every unignored file and its parents: a new file then changes
// the test's cache key, whatever the pathspec.
func List(t *testing.T, pathspec string) []string {
	t.Helper()
	paths := lsFiles(t, pathspec)
	all := paths
	if pathspec != "." {
		all = lsFiles(t, ".")
	}
	seen := map[string]bool{}
	for _, p := range all {
		for d := filepath.Dir(p); !seen[d]; d = filepath.Dir(d) {
			seen[d] = true
			_, _ = os.ReadDir(filepath.Join("..", d)) // read only to record it in the test log
		}
	}
	return paths
}

func lsFiles(t *testing.T, pathspec string) []string {
	t.Helper()
	cmd := exec.Command("git", "-C", "..", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", pathspec)
	cmd.Env = os.Environ()
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	var paths []string
	for p := range strings.SplitSeq(string(out), "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths
}
