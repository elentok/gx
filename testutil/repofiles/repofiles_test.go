package repofiles_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/repofiles"
)

// Not parallel: List runs `git -C ..` from the working directory.
func TestListIncludesUntrackedAndSkipsIgnored(t *testing.T) {
	repo := testutil.TempRepo(t)
	sub := filepath.Join(repo, "sub")
	for dir, files := range map[string]map[string]string{
		repo: {
			".gitignore":    "ignored.go\n",
			"new.go":        "package x\n",
			"ignored.go":    "package x\n",
			"with space.go": "package x\n",
		},
		sub: {},
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, body := range files {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Chdir(sub)

	got := repofiles.List(t, "*.go")

	for _, want := range []string{"new.go", "with space.go"} {
		if !slices.Contains(got, want) {
			t.Errorf("List = %q, want it to contain %q", got, want)
		}
	}
	if slices.Contains(got, "ignored.go") {
		t.Errorf("List = %q, must not contain the ignored file", got)
	}
}
