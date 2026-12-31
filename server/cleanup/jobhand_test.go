package cleanup_test

// The hand-ticked cases of the clean job: parts the list does not tick itself.

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil/agentfake"
)

// lost is what the read says each part would lose, by row name and part kind.
func (r cleanRig) lost(t *testing.T, req ops.CleanupCleanRequest) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, row := range r.list(t).Rows {
		for _, want := range req.Rows {
			if row.ID != want.ID {
				continue
			}
			for _, p := range row.Parts {
				if p.Lost != "" {
					out[filepath.Base(row.Name)+" "+p.Kind] = p.Lost
				}
			}
		}
	}
	return out
}

// workFolders are three merged branches' worktrees that hold work only a
// hand-ticked removal drops.
func workFolders(t *testing.T, repo string) (dirty, broken, unreadable string) {
	t.Helper()
	dirty = mergedWorktree(t, repo, "dirty")
	broken = mergedWorktree(t, repo, "broken")
	unreadable = mergedWorktree(t, repo, "unreadable")
	writeAged(t, filepath.Join(dirty, "scratch.txt"))
	writeAged(t, filepath.Join(broken, "scratch.txt"))
	if err := os.Remove(filepath.Join(broken, ".git")); err != nil {
		t.Fatal(err)
	}
	gitDir := strings.TrimSpace(gitIn(t, unreadable, "rev-parse", "--absolute-git-dir"))
	if err := os.WriteFile(filepath.Join(gitDir, "index"), []byte("not an index"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dirty, broken, unreadable
}

func TestCleanupClean_RemovesHandTickedFoldersThatHoldWork(t *testing.T) {
	repo := listRepo(t)
	dirty, broken, unreadable := workFolders(t, repo)
	r := startClean(t, repo)
	req := r.shown(t, "dirty", "broken", "unreadable")

	want := map[string]string{
		"dirty worktree":      "Uncommitted changes in 1 file",
		"broken worktree":     "The files in a broken folder",
		"unreadable worktree": "The files in an unreadable folder",
	}
	if got := r.lost(t, req); !maps.Equal(got, want) {
		t.Errorf("lost = %v, want %v", got, want)
	}

	job := r.clean(t, req)

	if job.Removed != 3 || len(job.Stayed) != 0 {
		t.Errorf("job = %+v, want 3 removed", job)
	}
	for _, folder := range []string{dirty, broken, unreadable} {
		if exists(folder) {
			t.Errorf("worktree %s is still there", folder)
		}
	}
	if records := gitIn(t, repo, "worktree", "list", "--porcelain"); strings.Count(records, "worktree ") != 1 {
		t.Errorf("records left:\n%s", records)
	}
	if got := gitIn(t, repo, "branch", "--list", "dirty", "broken", "unreadable"); got != "" {
		t.Errorf("branches left: %s", got)
	}
}

func TestCleanupClean_AHandTickedPartThatChangedSinceTheReadStays(t *testing.T) {
	repo := listRepo(t)
	dirty, broken, unreadable := workFolders(t, repo)
	locked := mergedWorktree(t, repo, "locked")
	writeAged(t, filepath.Join(locked, "scratch.txt"))
	r := startClean(t, repo)
	req := r.shown(t, "dirty", "broken", "unreadable", "locked")
	writeAged(t, filepath.Join(dirty, "new.txt"))
	writeAged(t, filepath.Join(unreadable, "new.txt"))
	if err := os.WriteFile(filepath.Join(broken, "scratch.txt"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitIn(t, repo, "worktree", "lock", locked)

	job := r.clean(t, req)

	const changed = "Changed since the page showed it"
	want := map[string]string{}
	for _, row := range req.Rows {
		want[row.ID] = changed
	}
	if got := stayed(job); !maps.Equal(got, want) || job.Removed != 0 {
		t.Errorf("job = %+v, want all to stay as changed", job)
	}
	for _, file := range []string{
		filepath.Join(dirty, "scratch.txt"), filepath.Join(broken, "scratch.txt"),
		filepath.Join(unreadable, "unreadable.txt"), filepath.Join(locked, "scratch.txt"),
	} {
		if !exists(file) {
			t.Errorf("%s is gone", file)
		}
	}
}

func TestCleanupClean_ANewFileInAHandTickedBrokenFolderKeepsIt(t *testing.T) {
	repo := listRepo(t)
	_, broken, _ := workFolders(t, repo)
	r := startClean(t, repo)
	req := r.shown(t, "broken")
	writeAged(t, filepath.Join(broken, "new.txt"))

	job := r.clean(t, req)

	want := map[string]string{req.Rows[0].ID: "Changed since the page showed it"}
	if got := stayed(job); !maps.Equal(got, want) || job.Removed != 0 {
		t.Errorf("job = %+v, want the row to stay as changed", job)
	}
	for _, name := range []string{"scratch.txt", "new.txt"} {
		if !exists(filepath.Join(broken, name)) {
			t.Errorf("%s is gone", name)
		}
	}
}

func TestCleanupClean_RemovesAHandTickedChatAndKeepsItsFolder(t *testing.T) {
	repo := listRepo(t)
	folder := mergedWorktree(t, repo, "chatfolder")
	dirty := mergedWorktree(t, repo, "dirty")
	writeAged(t, filepath.Join(dirty, "scratch.txt"))
	r := startClean(t, repo, servertest.WithEnv(agentfake.ProgramInputEnv+"=1", "CLAUDE_CONFIG_DIR="+t.TempDir()))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	evs, err := r.h.Client.Events(ctx, 0)
	if err != nil {
		t.Fatal(err)
	}
	starred, working := startChat(t, r.h, folder), startChat(t, r.h, folder)
	makeIdle(ctx, t, r.h, evs, starred)
	makeIdle(ctx, t, r.h, evs, working)
	for _, id := range []string{starred, working} {
		if code, out := r.post(t, "/v1/workspaces/star", wire.WorkspaceRequest{Targets: []string{id}}); code != 200 {
			t.Fatalf("POST star = %d %s", code, out)
		}
	}
	req := r.shown(t, "proj:chat:"+starred, "proj:chat:"+working, "dirty")
	lost := r.lost(t, req)
	if len(lost) != 3 || lost["dirty worktree"] == "" {
		t.Errorf("lost = %v, want both chats and the dirty files", lost)
	}
	reportState(ctx, t, r.h, evs, working, wire.SessionWorking)
	startChat(t, r.h, dirty)

	job := r.clean(t, req)

	want := map[string]string{
		"proj:chat:" + working: "The chat is working again",
		"proj:worktree:dirty":  "A chat is live in its worktree",
	}
	if got := stayed(job); !maps.Equal(got, want) || job.Removed != 1 {
		t.Errorf("job = %+v, want 1 removed and %v", job, want)
	}
	snap, err := r.h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range snap.Sessions {
		if s.ID == starred {
			t.Error("the hand-ticked chat is still there")
		}
	}
	if !exists(folder) || !exists(dirty) {
		t.Error("a folder of a chat or of a refused part is gone")
	}
}

// dirtyPushed is a worktree with an uncommitted file on an unmerged branch that
// origin has, so the list names the file and not the commits.
func dirtyPushed(t *testing.T, repo string) (wt, origin string) {
	t.Helper()
	oldBranch(t, repo, "pushed")
	origin = addOrigin(t, repo, "pushed")
	wt = filepath.Join(t.TempDir(), "wt")
	gitIn(t, repo, "worktree", "add", wt, "pushed")
	writeAged(t, filepath.Join(wt, "scratch.txt"))
	return wt, origin
}

func TestCleanupClean_AHandTickedPushedBranchGoesOnlyWhileOriginHasIt(t *testing.T) {
	// A fetch that prunes after the read must not turn the hand tick into consent
	// to drop commits the list never named.
	for name, tc := range map[string]struct{ deleted, prune bool }{
		"origin still has it":   {},
		"fetched refs are old":  {deleted: true},
		"pruned after the read": {deleted: true, prune: true},
	} {
		t.Run(name, func(t *testing.T) {
			repo := listRepo(t)
			wt, origin := dirtyPushed(t, repo)
			r := startClean(t, repo)
			req := r.shown(t, "pushed")
			if tc.deleted {
				gitIn(t, origin, "branch", "-D", "pushed")
			}
			if tc.prune {
				gitIn(t, repo, "fetch", "--prune", "origin")
			}

			job := r.clean(t, req)

			want := map[string]string{}
			if tc.deleted {
				want[req.Rows[0].ID] = "Origin no longer has every commit"
			}
			if got := stayed(job); !maps.Equal(got, want) {
				t.Errorf("stayed = %v, want %v", got, want)
			}
			if got := gitIn(t, repo, "branch", "--list", "pushed") != ""; got != tc.deleted {
				t.Errorf("branch pushed left = %v, want %v", got, tc.deleted)
			}
			if !tc.deleted && exists(wt) {
				t.Errorf("worktree %s is still there", wt)
			}
		})
	}
}

func TestCleanupClean_AHandTickedDirtyDetachedWorktreeStaysOnceOriginLostItsCommit(t *testing.T) {
	repo := listRepo(t)
	oldBranch(t, repo, "seen")
	origin := addOrigin(t, repo, "seen")
	wt := detachedOnOrigin(t, repo, "seen")
	writeAged(t, filepath.Join(wt, "scratch.txt"))
	r := startClean(t, repo)
	req := r.shown(t, "detached")
	gitIn(t, origin, "branch", "-D", "seen")

	job := r.clean(t, req)

	want := map[string]string{req.Rows[0].ID: "Origin no longer has every commit"}
	if got := stayed(job); !maps.Equal(got, want) {
		t.Errorf("stayed = %v, want %v", got, want)
	}
	if !exists(filepath.Join(wt, "scratch.txt")) {
		t.Error("the file is gone")
	}
}

func TestCleanupClean_RemovesAHandTickedPushedAtticBranch(t *testing.T) {
	const branch = "ralph-loop/attic/old"
	repo := listRepo(t)
	oldBranch(t, repo, branch)
	addOrigin(t, repo, branch)
	r := startClean(t, repo)
	req := r.shown(t, "old")

	want := map[string]string{"old branch": "1 commit"}
	if got := r.lost(t, req); !maps.Equal(got, want) {
		t.Errorf("lost = %v, want %v", got, want)
	}

	job := r.clean(t, req)

	if job.Removed != 1 || branches(t, repo) != "main\n" {
		t.Errorf("job = %+v, want the branch removed", job)
	}
}

func TestCleanupClean_NamesAndRemovesABrokenDetachedFolderWithCommitsOnNoBranch(t *testing.T) {
	repo := listRepo(t)
	oldBranch(t, repo, "gone")
	wt := detachedOnOrigin(t, repo, "gone")
	writeAged(t, filepath.Join(wt, "scratch.txt"))
	if err := os.Remove(filepath.Join(wt, ".git")); err != nil {
		t.Fatal(err)
	}
	r := startClean(t, repo)
	req := r.shown(t, "detached")

	want := map[string]string{"detached worktree": "The files in a broken folder, Commits on no branch"}
	if got := r.lost(t, req); !maps.Equal(got, want) {
		t.Errorf("lost = %v, want %v", got, want)
	}

	job := r.clean(t, req)

	if job.Removed != 1 {
		t.Errorf("job = %+v, want it removed", job)
	}
}
