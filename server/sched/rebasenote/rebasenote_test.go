package rebasenote_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/server/sched/rebasenote"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

var addr = tickets.Address{Project: "proj", Epic: "e", ID: "03"}

func head(t *testing.T, dir string) string {
	t.Helper()
	sha, err := git.RevParse(dir, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	return sha
}

func TestRebaseNote_WriteReplaceReadDelete(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	repo := testutil.TempRepo(t)
	oldTip := head(t, repo)
	testutil.WriteFile(t, repo, "a.txt", "a\n")
	testutil.CommitAll(t, repo, "a")
	midTip := head(t, repo)
	testutil.WriteFile(t, repo, "b.txt", "b\n")
	testutil.CommitAll(t, repo, "b")
	newTip := head(t, repo)

	if n, err := rebasenote.Read(store, addr); n != nil || err != nil {
		t.Fatalf("unrebased ticket note = %v, %v", n, err)
	}
	if err := rebasenote.Write(store, addr, repo, "base1", oldTip, midTip); err != nil {
		t.Fatal(err)
	}
	if err := rebasenote.Write(store, addr, repo, "base2", oldTip, newTip); err != nil {
		t.Fatal(err)
	}
	n, err := rebasenote.Read(store, addr)
	if err != nil {
		t.Fatal(err)
	}
	if n.NewBase != "base2" || !reflect.DeepEqual(n.Files, []string{"a.txt", "b.txt"}) {
		t.Fatalf("note = %+v, want the newer rebase", n)
	}
	rebasenote.Remove(store, addr)
	if n, err := rebasenote.Read(store, addr); n != nil || err != nil {
		t.Fatalf("after delete note = %v, %v", n, err)
	}
}

func TestBeforeLaunch_ProjectWithoutGitIsFine(t *testing.T) {
	t.Parallel()
	got, err := rebasenote.BeforeLaunch(t.TempDir(), addr, t.TempDir(), true)
	if err != nil || got.WipUndone || got.Note != nil {
		t.Fatalf("BeforeLaunch = %+v, %v", got, err)
	}
}

// Fresh, resumed and straggler launches all run BeforeLaunch: a WIP tip is
// undone with its edits staged; any other tip is left alone.
func TestBeforeLaunch_UndoesWipTipOnly(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	dir := testutil.TempRepo(t)
	base := head(t, dir)
	testutil.WriteFile(t, dir, "a.txt", "a\n")
	if err := history.MakeWipCommit(dir); err != nil {
		t.Fatal(err)
	}

	got, err := rebasenote.BeforeLaunch(store, addr, dir, true)
	if err != nil || !got.WipUndone {
		t.Fatalf("BeforeLaunch = %+v, %v", got, err)
	}
	if head(t, dir) != base {
		t.Fatal("tip is not the commit under the WIP commit")
	}
	if staged, _, err := git.Run(dir, nil, "diff", "--cached", "--name-only"); err != nil || strings.TrimSpace(staged) != "a.txt" {
		t.Fatalf("staged = %q, %v", staged, err)
	}
	if log, _, err := git.Run(dir, nil, "log", "--format=%B"); err != nil || strings.Contains(log, "Ralph-Loop-Wip") {
		t.Fatalf("branch still has a WIP commit: %q", log)
	}
	again, err := rebasenote.BeforeLaunch(store, addr, dir, true)
	if err != nil || again.WipUndone || head(t, dir) != base {
		t.Fatalf("second launch = %+v, %v", again, err)
	}
}

func TestOldBase_SurvivesALaunchClearsOnRebaseAndFinish(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	repo := testutil.TempRepo(t)
	tip := head(t, repo)
	if err := rebasenote.WriteOldBase(store, addr); err != nil {
		t.Fatal(err)
	}
	rebasenote.Remove(store, addr)
	if !rebasenote.HasOldBase(store, addr) {
		t.Fatal("a launch cleared the old-base note")
	}
	if err := rebasenote.Write(store, addr, repo, "b", tip, tip); err != nil {
		t.Fatal(err)
	}
	if rebasenote.HasOldBase(store, addr) {
		t.Fatal("a rebase kept the old-base note")
	}
	_ = rebasenote.WriteOldBase(store, addr)
	rebasenote.RemoveAll(store, addr)
	if rebasenote.HasOldBase(store, addr) {
		t.Fatal("finish kept the old-base note")
	}
}
