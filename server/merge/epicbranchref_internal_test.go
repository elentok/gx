package merge

import (
	"path/filepath"
	"testing"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

func TestEpicBranchRef(t *testing.T) {
	t.Parallel()
	epic := tickets.Epic{Name: "folder", BranchName: "named", ListedBranch: "listed"}
	cases := map[string]struct {
		branches []string
		want     string
	}{
		"listed wins":           {[]string{"listed", "named", "folder"}, "refs/heads/listed"},
		"branch_name next":      {[]string{"named", "folder"}, "refs/heads/named"},
		"folder last":           {[]string{"folder"}, "refs/heads/folder"},
		"skips a missing first": {[]string{"named"}, "refs/heads/named"},
		"none falls back":       {nil, "refs/heads/folder"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo := testutil.TempRepo(t)
			sha, err := git.RevParse(repo, "refs/heads/main")
			if err != nil {
				t.Fatal(err)
			}
			for _, b := range c.branches {
				testutil.WriteFile(t, filepath.Join(repo, ".git", "refs", "heads"), b, sha+"\n")
			}
			if got := epicBranchRef(repo, epic); got != c.want {
				t.Errorf("epicBranchRef = %q, want %q", got, c.want)
			}
		})
	}
}
