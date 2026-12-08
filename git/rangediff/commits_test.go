package rangediff_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/git/rangediff"
	"github.com/elentok/gx/testutil"
)

const trailerKey = "Ralph-Loop-Ticket"

var testEpics = []rangediff.EpicName{{Name: "renamed", Aliases: []string{"oldname", "listed"}}, {Name: "epic"}}

func stamped(t *testing.T, dir, file, subject string, trailers ...string) {
	t.Helper()
	testutil.WriteFile(t, dir, file, subject+"\n")
	testutil.CommitAll(t, dir, subject)
	for _, v := range trailers {
		if err := history.AppendTrailer(dir, trailerKey, v); err != nil {
			t.Fatalf("AppendTrailer: %v", err)
		}
	}
}

func commitsOf(t *testing.T, dir string) rangediff.CommitList {
	t.Helper()
	list, err := rangediff.ListCommits(dir, mustResolve(t, dir, "base", "HEAD"), "proj", testEpics)
	if err != nil {
		t.Fatalf("ListCommits: %v", err)
	}
	return list
}

func TestCommitsTrailersAreCanonical(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	mustGit(t, dir, "branch", "base")
	stamped(t, dir, "a", "modern", "proj:epic/01")
	stamped(t, dir, "b", "legacy", "epic/02")
	stamped(t, dir, "c", "renamed", "oldname/03")
	stamped(t, dir, "d", "renamed modern", "proj:oldname/03")
	stamped(t, dir, "e", "none")
	stamped(t, dir, "f", "garbage", "nonsense")
	stamped(t, dir, "g", "unknown epic", "other/04")
	stamped(t, dir, "h", "two lines", "epic/05", "epic/06")

	want := []string{"proj:epic/01", "proj:epic/02", "proj:renamed/03", "proj:renamed/03", "", "", "", ""}
	list := commitsOf(t, dir)
	if len(list.Commits) != len(want) {
		t.Fatalf("got %d commits, want %d", len(list.Commits), len(want))
	}
	for i, c := range list.Commits {
		if c.Ticket != want[i] {
			t.Errorf("%q: ticket = %q, want %q", c.Subject, c.Ticket, want[i])
		}
	}
	if list.Commits[0].Subject != "modern" || len(list.Commits[0].Files) != 1 || list.Commits[0].Time.IsZero() {
		t.Errorf("first commit = %+v", list.Commits[0])
	}
}

func TestCommitsSquashListsItsTickets(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	mustGit(t, dir, "branch", "base")
	stamped(t, dir, "a", "squash", "proj:epic/05", "epic/05", "oldname/06", "other/07", "listed/08")
	stamped(t, dir, "b", "single", "epic/01")
	mustGit(t, dir, "commit", "--allow-empty", "-m", "one-line squash",
		"-m", "Squashed commits:\n- tagged\n- untagged", "-m", "Ralph-Loop-Ticket: epic/02")

	commits := commitsOf(t, dir).Commits
	if got := commits[2].SquashedTickets; !slices.Equal(got, []string{"proj:epic/02"}) || commits[2].Ticket != "" {
		t.Errorf("one-line squash: tickets = %q, ticket = %q; want proj:epic/02 and none", got, commits[2].Ticket)
	}
	want := []string{"proj:epic/05", "proj:renamed/06", "proj:renamed/08"}
	if got := commits[0].SquashedTickets; !slices.Equal(got, want) || commits[0].Ticket != "" {
		t.Errorf("squash: tickets = %q, ticket = %q; want %q and none", got, commits[0].Ticket, want)
	}
	if got := commits[1].SquashedTickets; got != nil {
		t.Errorf("single-ticket commit: squashed tickets = %q, want none", got)
	}
}

func TestCommitsMergeAndEmptyCommit(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	mustGit(t, dir, "branch", "base")
	mustGit(t, dir, "checkout", "-b", "side")
	stamped(t, dir, "side.txt", "side work")
	mustGit(t, dir, "checkout", "main")
	stamped(t, dir, "main.txt", "main work")
	mustGit(t, dir, "commit", "--allow-empty", "-m", "empty one")
	mustGit(t, dir, "merge", "--no-ff", "-m", "merge side", "side")

	byName := map[string]rangediff.Commit{}
	for _, c := range commitsOf(t, dir).Commits {
		byName[c.Subject] = c
	}
	if m := byName["merge side"]; !m.Merge || len(m.Files) != 0 {
		t.Errorf("merge commit = %+v, want merge with no files", m)
	}
	if e, ok := byName["empty one"]; !ok || e.Merge || len(e.Files) != 0 {
		t.Errorf("empty commit = %+v, ok=%v", e, ok)
	}
	if byName["main work"].Merge || len(byName["main work"].Files) != 1 {
		t.Errorf("plain commit = %+v", byName["main work"])
	}
}

func TestCommitsTruncatesAtCapButFileListCoversRange(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	mustGit(t, dir, "branch", "base")
	stamped(t, dir, "late.txt", "has a file")
	testutil.AppendEmptyCommits(t, dir, "main", rangediff.MaxCommits)
	list := commitsOf(t, dir)
	if len(list.Commits) != rangediff.MaxCommits || !list.Truncated {
		t.Fatalf("got %d commits truncated=%v", len(list.Commits), list.Truncated)
	}
	if list.Commits[0].Subject != "has a file" {
		t.Errorf("first = %q, want the oldest commit", list.Commits[0].Subject)
	}
	files := listByPath(t, dir, mustResolve(t, dir, "base", "HEAD"))
	if _, ok := files["late.txt"]; !ok {
		t.Errorf("file list = %+v, want late.txt", files)
	}
}

func TestNarrowFilesAndPatchesPerCommit(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	mustGit(t, dir, "branch", "base")
	testutil.WriteFile(t, dir, "x.txt", "one\n")
	testutil.CommitAll(t, dir, "c1")
	testutil.WriteFile(t, dir, "y.txt", "y\n")
	testutil.CommitAll(t, dir, "c2 between")
	testutil.WriteFile(t, dir, "x.txt", "one\ntwo\n")
	testutil.CommitAll(t, dir, "c3")
	r := mustResolve(t, dir, "base", "HEAD")
	list := commitsOf(t, dir)
	c1, c2, c3 := list.Commits[0].SHA, list.Commits[1].SHA, list.Commits[2].SHA

	// Selection order does not matter; range order wins.
	files, err := rangediff.ListFilesIn(dir, r, []string{c3, c1})
	if err != nil {
		t.Fatalf("ListFilesIn: %v", err)
	}
	if len(files.Files) != 1 || files.Files[0].Path != "x.txt" || files.Files[0].Added != 2 {
		t.Fatalf("files = %+v, want x.txt only with 2 added lines", files.Files)
	}
	ps, err := rangediff.PatchesIn(dir, r, []string{c3, c1}, files.Files[0])
	if err != nil {
		t.Fatalf("PatchesIn: %v", err)
	}
	if len(ps) != 2 || ps[0].SHA != c1 || ps[0].Subject != "c1" || ps[1].SHA != c3 || ps[1].Subject != "c3" {
		t.Fatalf("patches = %+v, want c1 then c3", ps)
	}
	if _, err := rangediff.PatchesIn(dir, r, []string{c2}, files.Files[0]); err != nil {
		t.Errorf("unrelated commit: %v", err)
	}
}

func TestNarrowFilesKeepNetStatusAndRename(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	body := "l1\nl2\nl3\nl4\nl5\nl6\nl7\nl8\n"
	testutil.WriteFile(t, dir, "old.txt", body)
	testutil.CommitAll(t, dir, "seed")
	mustGit(t, dir, "branch", "base")
	testutil.WriteFile(t, dir, "new.txt", "n\n")
	testutil.CommitAll(t, dir, "add new")
	testutil.WriteFile(t, dir, "new.txt", "n\nm\n")
	testutil.CommitAll(t, dir, "edit new")
	mustGit(t, dir, "mv", "old.txt", "moved.txt")
	testutil.CommitAll(t, dir, "rename old")
	testutil.WriteFile(t, dir, "moved.txt", body+"l9\n")
	testutil.CommitAll(t, dir, "edit moved")
	r := mustResolve(t, dir, "base", "HEAD")
	var shas []string
	for _, c := range commitsOf(t, dir).Commits {
		shas = append(shas, c.SHA)
	}

	list, err := rangediff.ListFilesIn(dir, r, shas)
	if err != nil {
		t.Fatalf("ListFilesIn: %v", err)
	}
	got := map[string]rangediff.File{}
	for _, f := range list.Files {
		got[f.Path] = f
	}
	if f := got["new.txt"]; f.Status != "A" || f.Added != 2 {
		t.Errorf("new.txt = %+v, want status A with 2 added", f)
	}
	if f := got["moved.txt"]; f.Status != "R" || f.OldPath != "old.txt" {
		t.Errorf("moved.txt = %+v, want R from old.txt", f)
	}
	if len(list.Files) != 2 {
		t.Errorf("files = %+v, want 2", list.Files)
	}
}

func TestNarrowMergeCommitHasNoPatchAndUnknownSHAIsRefused(t *testing.T) {
	t.Parallel()
	dir := testutil.TempRepo(t)
	mustGit(t, dir, "branch", "base")
	mustGit(t, dir, "checkout", "-b", "side")
	stamped(t, dir, "side.txt", "side work")
	mustGit(t, dir, "checkout", "main")
	stamped(t, dir, "main.txt", "main work")
	mustGit(t, dir, "merge", "--no-ff", "-m", "merge side", "side")
	r := mustResolve(t, dir, "base", "HEAD")
	merge := mustGit(t, dir, "rev-parse", "HEAD")

	files, err := rangediff.ListFilesIn(dir, r, []string{merge})
	if err != nil || len(files.Files) != 0 {
		t.Fatalf("merge files = %+v err=%v, want none", files.Files, err)
	}
	ps, err := rangediff.PatchesIn(dir, r, []string{merge}, rangediff.File{Path: "side.txt", Status: "A"})
	if err != nil || len(ps) != 0 {
		t.Fatalf("merge patches = %+v err=%v, want none", ps, err)
	}

	outside := mustGit(t, dir, "rev-parse", "base")
	var ue *rangediff.UnknownCommitError
	if _, err := rangediff.ListFilesIn(dir, r, []string{outside}); !errors.As(err, &ue) {
		t.Errorf("ListFilesIn err = %v, want UnknownCommitError", err)
	}
	if _, err := rangediff.PatchesIn(dir, r, []string{outside}, rangediff.File{Path: "a"}); !errors.As(err, &ue) {
		t.Errorf("PatchesIn err = %v, want UnknownCommitError", err)
	}
}
