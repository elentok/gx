package designflows

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

// Large: the review bundle could mix tickets into one range of a real git history, which a smaller test without real commits cannot see.
func TestReviewBundleScenario_PutsEachTicketsFileInItsOwnRange(t *testing.T) {
	t.Parallel()
	r := start(t, "review-bundle")
	// The fixture PATH has no git, which review-bundle needs.
	tools := t.TempDir()
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(gitBin, filepath.Join(tools, "git")); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(filepath.Dir(filepath.Dir(r.StateDir)), "repo")
	run := func(bin string, args ...string) {
		t.Helper()
		cmd := exec.Command(bin, args...)
		cmd.Dir = repo
		cmd.Env = append(slices.Clone(r.Env), "PATH="+tools)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s %v: %v\n%s", filepath.Base(bin), args, err, out)
		}
	}

	// One repo, so the epics run one after the other.
	for _, e := range []struct{ epic, branch string }{
		{"bundle-epic", "bundle-epic"},
		{"renamed-epic", "first-name-epic"},
	} {
		out := t.TempDir()
		run(gitBin, "checkout", "-q", e.branch)
		run(fixturetest.GxBin, "tickets", "review-bundle", "demo:"+e.epic, "--out", out)

		file := func(n int) string { return fmt.Sprintf("%s/t%02d.go", e.branch, n) }
		var first []string
		for n := 1; n <= 12; n++ {
			first = append(first, file(n))
		}
		second := []string{e.branch + "/no_ticket.go", file(13), file(14)}
		for i, want := range [][]string{first, second} {
			if got := rangeDiffFiles(t, out, i+1); !slices.Equal(got, want) {
				t.Errorf("%s range %d files = %v, want %v", e.epic, i+1, got, want)
			}
		}
	}
	r.Stop(t)
}

var diffHeader = regexp.MustCompile(`(?m)^diff --git a/\S+ b/(\S+)$`)

// rangeDiffFiles is the sorted files range n's diff files hold.
func rangeDiffFiles(t *testing.T, dir string, n int) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, fmt.Sprintf("range-%d-*.diff", n)))
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range diffHeader.FindAllStringSubmatch(string(data), -1) {
			files = append(files, m[1])
		}
	}
	slices.Sort(files)
	return files
}
