package ticketsreview

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/git"
)

// gitIn runs one git command in repo and returns its trimmed output.
func gitIn(t *testing.T, repo string, args ...string) string {
	t.Helper()
	stdout, stderr, err := git.Run(repo, cmdtest.EnvFor(t), args...)
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, stderr)
	}
	return strings.TrimSpace(stdout)
}

func writeRepoFiles(t *testing.T, repo string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(repo, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// onTrunk commits files to main and merges them into the epic branch, so they
// are older than the review range.
func onTrunk(t *testing.T, repo string, files map[string]string) {
	t.Helper()
	gitIn(t, repo, "checkout", "main")
	writeRepoFiles(t, repo, files)
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-m", "trunk files")
	gitIn(t, repo, "checkout", "ralph-loop/epic")
	gitIn(t, repo, "merge", "main")
}

// numberedLines is a file long enough for git to see a move with one edit.
func numberedLines(name string) string {
	var b strings.Builder
	for _, n := range []string{"one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"} {
		fmt.Fprintf(&b, "%s %s\n", name, n)
	}
	return b.String()
}

func TestExecute_TicketsReviewBundle_MoveWithEditsShowsOnlyChangedLines(t *testing.T) {
	t.Parallel()
	repo, _ := reviewBundleRepo(t, nil)
	onTrunk(t, repo, map[string]string{"pkg/old.go": numberedLines("line")})
	gitIn(t, repo, "mv", "pkg/old.go", "pkg/new.go")
	writeRepoFiles(t, repo, map[string]string{"pkg/new.go": strings.Replace(numberedLines("line"), "line ten", "EDITED", 1)})
	gitIn(t, repo, "commit", "-am", "epic/01: move")

	_, diffs := reviewBundleOutput(t, repo)

	if !strings.Contains(diffs, "\n+EDITED\n") {
		t.Errorf("diffs lack the changed line:\n%s", diffs)
	}
	if strings.Contains(diffs, "line one") {
		t.Errorf("diffs hold an unchanged line:\n%s", diffs)
	}
}

func TestExecute_TicketsReviewBundle_MovesOfOddPathsIgnoreUserConfig(t *testing.T) {
	t.Parallel()
	repo, _ := reviewBundleRepo(t, nil)
	onTrunk(t, repo, map[string]string{
		"pkg/q\"é.go":  numberedLines("quoted"),
		"pkg/plain.go": numberedLines("plain"),
		"pkg/src.go":   numberedLines("copied"),
	})
	gitIn(t, repo, "mv", "pkg/q\"é.go", "pkg/unquoted.go")
	gitIn(t, repo, "mv", "pkg/plain.go", "pkg/a b.go")
	// The edits make both moves inexact, so a rename limit of 1 would drop them.
	writeRepoFiles(t, repo, map[string]string{
		"pkg/unquoted.go": numberedLines("quoted") + "more\n",
		"pkg/a b.go":      numberedLines("plain") + "more\n",
		"pkg/src.go":      numberedLines("copied") + "more\n",
		"pkg/copy.go":     numberedLines("copied"),
	})
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-m", "epic/01: moves")
	gitIn(t, repo, "config", "diff.renames", "copies")
	gitIn(t, repo, "config", "diff.renameLimit", "1")

	index, diffs := reviewBundleOutput(t, repo)

	for _, want := range []string{
		"- pkg/q\"é.go: moved to pkg/unquoted.go\n",
		"- pkg/plain.go: moved to pkg/a b.go\n",
		"- pkg/copy.go: go, diff-go-1.diff\n",
	} {
		if !strings.Contains(index, want) {
			t.Errorf("index.md missing %q:\n%s", want, index)
		}
	}
	for _, want := range []string{
		"rename from \"pkg/q\\\"é.go\"\nrename to pkg/unquoted.go\n",
		"rename from pkg/plain.go\nrename to pkg/a b.go\n",
	} {
		if !strings.Contains(diffs, want) {
			t.Errorf("diffs missing %q:\n%s", want, diffs)
		}
	}
	if strings.Contains(diffs, "copy from") {
		t.Errorf("diffs hold a copy:\n%s", diffs)
	}
}

func TestExecute_TicketsReviewBundle_MoveIsExcludedOnlyWhenBothPathsAre(t *testing.T) {
	t.Parallel()
	repo, _ := reviewBundleRepo(t, nil)
	onTrunk(t, repo, map[string]string{
		"pkg/hidden.go":    numberedLines("hidden"),
		"pkg/testdata/old": numberedLines("data"),
	})
	gitIn(t, repo, "mv", "pkg/hidden.go", "pkg/testdata/hidden.go")
	gitIn(t, repo, "mv", "pkg/testdata/old", "pkg/testdata/new")
	writeRepoFiles(t, repo, map[string]string{"pkg/testdata/hidden.go": numberedLines("hidden") + "SNEAKY\n"})
	gitIn(t, repo, "commit", "-am", "epic/01: moves")

	index, diffs := reviewBundleOutput(t, repo)

	for _, want := range []string{
		"- pkg/testdata/hidden.go: go, diff-go-1.diff\n",
		"- pkg/testdata/new: excluded (fixture)\n",
		"- pkg/testdata/old: moved to pkg/testdata/new\n",
	} {
		if !strings.Contains(index, want) {
			t.Errorf("index.md missing %q:\n%s", want, index)
		}
	}
	if !strings.Contains(diffs, "\n+SNEAKY\n") {
		t.Errorf("diffs lack the edit of the file moved into testdata:\n%s", diffs)
	}
	if strings.Contains(diffs, "pkg/testdata/new") {
		t.Errorf("diffs hold the move between two excluded paths:\n%s", diffs)
	}
}
