package prrebase_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/server/merge/prrebase"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/ghfake"
)

// repo is an origin and its project repo, checked out on branch "epic" with one
// pushed commit.
type repo struct {
	t      *testing.T
	origin *ghfake.Origin
	dir    string
}

func newRepo(t *testing.T) repo {
	t.Helper()
	o := ghfake.NewOrigin(t, "main")
	r := repo{t: t, origin: o, dir: o.Local}
	r.git("checkout", "-q", "-b", "epic")
	r.commit("epic.txt", "epic\n")
	r.git("push", "-q", "origin", "epic")
	return r
}

func (r repo) git(args ...string) string {
	r.t.Helper()
	return testutil.GitOutput(r.t, r.dir, args...)
}

func (r repo) commit(file, content string) {
	r.t.Helper()
	testutil.WriteFile(r.t, r.dir, file, content)
	testutil.CommitAll(r.t, r.dir, "Write "+file)
}

// pushElsewhere commits on branch and pushes it, leaving the worktree on epic as
// it was: what another clone's push looks like from here.
func (r repo) pushElsewhere(branch, file, content string) {
	r.t.Helper()
	r.git("fetch", "-q", "origin")
	r.git("checkout", "-q", "--detach", "origin/"+branch)
	r.commit(file, content)
	r.git("push", "-q", "origin", "HEAD:refs/heads/"+branch)
	r.git("checkout", "-q", "epic")
}

func (r repo) originTip() string {
	r.t.Helper()
	return testutil.GitOutput(r.t, r.origin.Bare, "rev-parse", "epic")
}

func (r repo) assertStopped(conflict error, foreign bool, file string) {
	r.t.Helper()
	var got *prrebase.ConflictError
	if !errors.As(conflict, &got) || got.Foreign != foreign || !slices.Equal(got.Files, []string{file}) {
		r.t.Errorf("Rebase() error = %v, want ConflictError{Foreign: %v, Files: [%s]}", conflict, foreign, file)
	}
	if busy, err := history.RebaseInProgress(r.dir); err != nil || busy {
		r.t.Errorf("RebaseInProgress() = %v, %v, want false", busy, err)
	}
}

func TestRebaseKeepsRemoteCommitsAndPushesOnce(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.pushElsewhere("epic", "theirs.txt", "theirs\n")
	r.pushElsewhere("main", "trunk.txt", "trunk\n")
	r.commit("local.txt", "local\n")
	leased := r.originTip()

	tip, err := prrebase.Rebase(r.dir, "epic", "main", "")
	if err != nil || tip != leased {
		t.Fatalf("Rebase() = %q, %v, want %q, nil", tip, err, leased)
	}
	if got, want := r.originTip(), r.git("rev-parse", "HEAD"); got != want {
		t.Errorf("origin epic = %s, want %s", got, want)
	}
	got := r.git("ls-files", "epic.txt", "local.txt", "theirs.txt", "trunk.txt")
	if want := "epic.txt\nlocal.txt\ntheirs.txt\ntrunk.txt"; got != want {
		t.Errorf("files after Rebase() = %q, want %q", got, want)
	}
	r.git("merge-base", "--is-ancestor", "origin/main", "HEAD")

	pushes := len(r.origin.Pushes())
	if _, err := prrebase.Rebase(r.dir, "epic", "main", ""); err != nil {
		t.Fatalf("second Rebase() error = %v", err)
	}
	if got := len(r.origin.Pushes()); got != pushes {
		t.Errorf("pushes after a second Rebase() = %d, want %d", got, pushes)
	}
}

func TestRebaseStopsOnForeignConflict(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.pushElsewhere("epic", "epic.txt", "theirs\n")
	r.commit("epic.txt", "local\n")
	before, leased := r.git("rev-parse", "HEAD"), r.originTip()

	tip, err := prrebase.Rebase(r.dir, "epic", "main", "")
	r.assertStopped(err, true, "epic.txt")
	if got := r.git("rev-parse", "HEAD"); got != before || tip != leased || r.originTip() != leased {
		t.Errorf("HEAD, tip, origin = %s, %s, %s, want %s, %s, %s", got, tip, r.originTip(), before, leased, leased)
	}
}

func TestRebaseStopsOnTrunkConflictWithRemoteCommitsKept(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.pushElsewhere("epic", "theirs.txt", "theirs\n")
	r.pushElsewhere("main", "epic.txt", "trunk\n")
	leased := r.originTip()

	tip, err := prrebase.Rebase(r.dir, "epic", "main", "")
	r.assertStopped(err, false, "epic.txt")
	if got := r.git("rev-parse", "HEAD"); got != leased || tip != leased || r.originTip() != leased {
		t.Errorf("HEAD, tip, origin = %s, %s, %s, want all %s", got, tip, r.originTip(), leased)
	}
}

func TestRebaseStackedReplaysOnlyCommitsAboveThePoint(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	point := r.git("rev-parse", "HEAD")
	r.commit("child.txt", "child\n")
	r.git("push", "-q", "origin", "epic")
	// The parent epic landed on main, changed in review: replaying it would conflict.
	r.pushElsewhere("main", "epic.txt", "reviewed\n")

	if _, err := prrebase.Rebase(r.dir, "epic", "main", point); err != nil {
		t.Fatalf("Rebase() error = %v", err)
	}
	if got := r.git("rev-list", "--count", "origin/main..HEAD"); got != "1" {
		t.Errorf("commits above origin/main = %s, want 1", got)
	}
}

// rejectPushes makes origin refuse every push from now on.
func (r repo) rejectPushes() {
	r.t.Helper()
	hook := filepath.Join(r.origin.Bare, "hooks", "pre-receive")
	if err := os.WriteFile(hook, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		r.t.Fatal(err)
	}
}

func TestRebaseRestoresTheBranchWhenThePushIsRejected(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	before := r.git("rev-parse", "HEAD")
	r.pushElsewhere("epic", "theirs.txt", "theirs\n")
	r.pushElsewhere("main", "trunk.txt", "trunk\n")
	leased := r.originTip()
	r.rejectPushes()

	_, err := prrebase.Rebase(r.dir, "epic", "main", "")
	if !errors.Is(err, prrebase.ErrPushFailed) {
		t.Errorf("Rebase() error = %v, want ErrPushFailed", err)
	}
	if got := r.git("rev-parse", "HEAD"); got != before || r.originTip() != leased {
		t.Errorf("HEAD, origin = %s, %s, want %s, %s", got, r.originTip(), before, leased)
	}
}

func TestRejectedPushKeepsABranchThatGainedACommit(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.pushElsewhere("main", "trunk.txt", "trunk\n")
	before := r.git("rev-parse", "HEAD")
	r.git("fetch", "-q", "origin")
	r.git("rebase", "-q", "origin/main")
	r.commit("landed.txt", "landed\n")
	head := r.git("rev-parse", "HEAD")
	r.rejectPushes()

	err := prrebase.Push(r.dir, "epic", "origin/main", before, before)
	if !errors.Is(err, prrebase.ErrPushFailed) {
		t.Errorf("Push() error = %v, want ErrPushFailed", err)
	}
	if got := r.git("rev-parse", "HEAD"); got != head {
		t.Errorf("HEAD = %s, want it kept at %s", got, head)
	}
}

func TestRebaseRefusesADirtyWorktree(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	testutil.WriteFile(t, r.dir, "notes.txt", "draft\n")

	_, err := prrebase.Rebase(r.dir, "epic", "main", "")
	if err == nil || !strings.Contains(err.Error(), "notes.txt") {
		t.Errorf("Rebase() error = %v, want one naming notes.txt", err)
	}
}

func TestRebaseRefusesAnotherBranch(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	r.git("checkout", "-q", "main")
	before := r.git("rev-parse", "HEAD")

	if _, err := prrebase.Rebase(r.dir, "epic", "main", ""); err == nil {
		t.Error("Rebase() on main = nil error, want a refusal")
	}
	if got := r.git("rev-parse", "HEAD"); got != before {
		t.Errorf("HEAD = %s, want %s", got, before)
	}
}
