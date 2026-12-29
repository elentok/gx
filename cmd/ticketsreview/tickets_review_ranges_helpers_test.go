package ticketsreview

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/git"
)

// commitForTicket commits files with a Ralph-Loop-Ticket line naming ticket.
func commitForTicket(t *testing.T, repo, ticket string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	env := cmdtest.EnvFor(t)
	for _, args := range [][]string{{"add", "."}, {"commit", "-m", "work\n\nRalph-Loop-Ticket: " + ticket}} {
		if _, stderr, err := git.Run(repo, env, args...); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, stderr)
		}
	}
}

// checkLineCounts fails unless the last part of index.md's line counts is want,
// where each "DIR/" stands for the bundle directory.
func checkLineCounts(t *testing.T, index, out, want string) {
	t.Helper()
	want = "\n## Line counts\n\n" + strings.ReplaceAll(want, "DIR/", out+string(filepath.Separator)) + "\n\n## "
	if !strings.Contains(index, want) {
		t.Errorf("index.md missing %q:\n%s", want, index)
	}
}

// rangeBundle runs the command and returns index.md, the bundle directory and,
// per range number, the sorted files that range's diff files hold.
func rangeBundle(t *testing.T, repo string) (index, out string, ranges map[string][]string) {
	t.Helper()
	out = filepath.Join(t.TempDir(), "bundle")
	if _, err := runIn(t, repo, "tickets", "review-bundle", "proj:epic", "--out", out); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(out, "index.md"))
	if err != nil {
		t.Fatal(err)
	}
	names, err := filepath.Glob(filepath.Join(out, "range-*.diff"))
	if err != nil {
		t.Fatal(err)
	}
	ranges = map[string][]string{}
	for _, name := range names {
		diff, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		n := strings.Split(filepath.Base(name), "-")[1]
		for line := range strings.Lines(string(diff)) {
			if rest, ok := strings.CutPrefix(line, "diff --git a/"); ok {
				file, _, _ := strings.Cut(rest, " b/")
				ranges[n] = append(ranges[n], file)
			}
		}
	}
	for n := range ranges {
		slices.Sort(ranges[n])
	}
	return string(data), out, ranges
}
