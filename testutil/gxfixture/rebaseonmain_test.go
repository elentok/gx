package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
)

func (r *running) epicRows(t *testing.T) map[string]wire.EpicListRow {
	t.Helper()
	rows := map[string]wire.EpicListRow{}
	for _, row := range r.Epics(t).Epics {
		rows[row.Name] = row
	}
	return rows
}

func TestRebaseOnMain_ConflictAndChainShapesHaveTheirBranchState(t *testing.T) {
	r := start(t, "rebase-on-main")
	for _, id := range []string{"01", "02"} {
		r.WaitStatus(t, project+":running/"+id, "claimed")
	}
	item := func(epic, id string) string { return "ralph-loop/" + epic + "-item-" + id }
	conflicts := func(branch string) bool {
		_, _, err := git.Run(r.Repo(), nil, "merge-tree", "--write-tree", "main", branch)
		return err != nil
	}
	for _, name := range []string{"rebasing", "failed", "conflict-feature", "conflict-ticket", "conflict-ticket-fixed", "leaf-chain", "finished-base", "old-base-then-fixed"} {
		if !git.RefExists(r.Repo(), "refs/heads/"+name) {
			t.Fatalf("%s has no feature branch", name)
		}
		if merged, err := git.IsAncestor(r.Repo(), "main", name); err != nil || merged {
			t.Errorf("%s: trunk has not moved past the feature branch (ancestor=%v, err=%v)", name, merged, err)
		}
	}
	for name, want := range map[string]bool{"rebasing": false, "failed": true, "conflict-feature": true, "conflict-ticket": false} {
		if got := conflicts(name); got != want {
			t.Errorf("feature branch %s conflicts with trunk = %v, want %v", name, got, want)
		}
	}
	for _, name := range []string{"conflict-ticket", "conflict-ticket-fixed", "old-base-then-fixed"} {
		if merged, err := git.IsAncestor(r.Repo(), name, item(name, "01")); err != nil || !merged {
			t.Errorf("%s: ticket branch is not cut from the feature branch (ancestor=%v, err=%v)", name, merged, err)
		}
		// Rebased onto the new feature tip (feature plus trunk), the ticket clashes.
		if !conflicts(item(name, "01")) {
			t.Errorf("%s: ticket branch does not conflict with trunk", name)
		}
	}
	for _, c := range [][2]string{{item("leaf-chain", "01"), item("leaf-chain", "02")}, {item("finished-base", "01"), item("finished-base", "02")}} {
		if merged, err := git.IsAncestor(r.Repo(), c[0], c[1]); err != nil || !merged {
			t.Errorf("%s is not cut from %s (ancestor=%v, err=%v)", c[1], c[0], merged, err)
		}
	}
}

// An empty commondir is what the post-start steps of this scenario read while
// the server is still writing a worktree entry.
func TestFixtureGit_WaitsOutAHalfWrittenWorktreeEntry(t *testing.T) {
	t.Parallel()
	repo, dir := testutil.TempRepo(t), t.TempDir()
	f := &fixture{env: os.Environ()}
	if err := f.git(repo, "worktree", "add", "-q", "-b", "other", filepath.Join(dir, "other")); err != nil {
		t.Fatal(err)
	}
	commondir := filepath.Join(repo, ".git", "worktrees", "other", "commondir")
	full, err := os.ReadFile(commondir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(commondir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	// The writer finishes its entry after the add has started.
	time.AfterFunc(200*time.Millisecond, func() { finished <- os.WriteFile(commondir, full, 0o644) })

	err = f.git(repo, "worktree", "add", "-q", "-b", "second", filepath.Join(dir, "second"))

	if werr := <-finished; werr != nil {
		t.Fatal(werr)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestRebaseOnMain_RefusedShapeHasItsPanelAndRemoteCommits(t *testing.T) {
	r := start(t, "rebase-on-main")

	for _, id := range []string{"04", "05"} {
		r.WaitStatus(t, "gx-refused:slow-tests/"+id, "claimed")
	}
	var d wire.EpicDetail
	var err error
	testutil.Poll(30*time.Second, 100*time.Millisecond, func() bool {
		d, err = apiclient.New(r.Socket).Reads.EpicDetail(context.Background(), "gx-refused:slow-tests")
		return err != nil || d.State == wire.EpicStateRunning
	})
	if err != nil {
		t.Fatal(err)
	}
	if d.State != wire.EpicStateRunning {
		t.Errorf("state = %q, want %q", d.State, wire.EpicStateRunning)
	}
	p := d.RebasePanel
	if p == nil || !p.PushAgain || len(p.Steps) != 5 || p.Steps[2].Title != "Rebased ticket branches · 3 of 3" {
		t.Errorf("rebase panel = %+v, want a refused push after 3 of 3 ticket branches", p)
	}

	if !d.Queued {
		t.Error("the refused epic is not queued, so its header does not read Running")
	}

	own := filepath.Join(r.Root(), "gx-refused-repo")
	out, _, err := git.Run(own, nil, "log", "--format=%s (%an)", "slow-tests..origin/slow-tests")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(out), "Bump retry count (Dana)\nFix flaky timeout (Dana)"; got != want {
		t.Errorf("commits only on origin = %q, want %q", got, want)
	}
}

func TestRebaseOnMain_EachShapeHasItsGitAndTicketState(t *testing.T) {
	r := start(t, "rebase-on-main")
	for _, name := range []string{"running", "pr"} {
		for _, id := range []string{"01", "02"} {
			r.WaitStatus(t, project+":"+name+"/"+id, "claimed")
		}
	}
	var rows map[string]wire.EpicListRow
	// The watcher's first poll fills the live PR info.
	if !testutil.Poll(30*time.Second, 100*time.Millisecond, func() bool {
		rows = r.epicRows(t)
		return rows["pr"].PR != nil
	}) {
		t.Fatalf("pr epic has no PR in %+v", rows["pr"])
	}
	for _, name := range []string{"idle", "running", "pr", "pushed-no-pr", "merging", "stacked", "no-branch"} {
		if _, ok := rows[name]; !ok {
			t.Fatalf("no epic %s in the epic list", name)
		}
	}
	for _, name := range []string{"idle", "running", "pr", "pushed-no-pr", "merging", "stacked"} {
		if !git.RefExists(r.Repo(), "refs/heads/"+name) {
			t.Errorf("%s has no feature branch", name)
		}
		if merged, err := git.IsAncestor(r.Repo(), "main", name); err != nil || merged {
			t.Errorf("%s: trunk has not moved past the feature branch (ancestor=%v, err=%v)", name, merged, err)
		}
	}
	if git.RefExists(r.Repo(), "refs/heads/no-branch") {
		t.Error("no-branch has a feature branch")
	}
	for _, name := range []string{"idle", "running", "pr", "pushed-no-pr", "merging", "stacked", "no-branch"} {
		onOrigin := git.RefExists(r.Repo(), "refs/remotes/origin/"+name)
		if want := name == "pr" || name == "pushed-no-pr"; onOrigin != want {
			t.Errorf("%s: origin branch = %v, want %v", name, onOrigin, want)
		}
	}
	if rows["pushed-no-pr"].PR != nil || rows["idle"].PR != nil {
		t.Error("only the pr epic has a PR")
	}
	if rows["merging"].State != wire.EpicListMerging {
		t.Errorf("merging state = %q, want %q", rows["merging"].State, wire.EpicListMerging)
	}
	if got := rows["stacked"].Blockers; len(got) != 1 || !strings.Contains(got[0].Address, "stacked-base") {
		t.Errorf("stacked blockers = %+v, want stacked-base", got)
	}
	if rows["idle"].Queued {
		t.Error("idle has a live agent")
	}
}
