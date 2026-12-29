package testutil_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
)

func TestRepoLog_SubjectsNewestFirstAsGitPrintsThem(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	initial := testutil.RepoLog(t, dir)
	testutil.WriteFile(t, dir, "a.txt", "a")
	testutil.CommitAll(t, dir, "second line one\nline two\n\nbody")

	got := testutil.RepoLog(t, dir)

	if len(initial) != 1 || !slices.Equal(got, []string{"second line one line two", initial[0]}) {
		t.Errorf("RepoLog = %q after %q, want the joined subject first", got, initial)
	}
}

func TestRepoLog_ReadsPackedRefs(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	ref := filepath.Join(dir, ".git", "refs", "heads", "main")
	hash, err := os.ReadFile(ref)
	if err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, dir, ".git/packed-refs",
		"# pack-refs with: peeled fully-peeled sorted\n"+strings.TrimSpace(string(hash))+" refs/heads/main\n")
	if err := os.Remove(ref); err != nil {
		t.Fatal(err)
	}

	if got := testutil.RepoLog(t, dir); len(got) != 1 {
		t.Errorf("RepoLog = %q, want the one commit", got)
	}
}

func TestRepoLog_EmptyWithoutACommit(t *testing.T) {
	t.Parallel()
	for name, dir := range map[string]string{
		"no repo":         t.TempDir(),
		"missing dir":     filepath.Join(t.TempDir(), "missing"),
		"empty bare repo": testutil.TempEmptyBareRepo(t),
	} {
		if got := testutil.RepoLog(t, dir); len(got) != 0 {
			t.Errorf("%s: RepoLog = %q, want nothing", name, got)
		}
	}
}

func TestRepoLog_BareRepoShowsPushedCommits(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	testutil.WriteFile(t, dir, "a.txt", "a")
	testutil.CommitAll(t, dir, "second")
	remote := testutil.TempEmptyBareRepo(t)

	testutil.PushBranchWithUpstream(t, dir, remote, "main")

	got := testutil.RepoLog(t, remote)
	if len(got) != 2 || got[0] != "second" {
		t.Errorf("RepoLog = %q, want the two pushed commits", got)
	}
}
