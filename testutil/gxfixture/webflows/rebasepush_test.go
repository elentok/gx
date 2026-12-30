package webflows

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/tickets/ticketlog"
)

func TestRebaseOnMain_PushShapesHaveTheirRepoTicketAndOriginState(t *testing.T) {
	r := start(t, "rebase-on-main")
	const project = limitseed.Project
	for _, name := range []string{"merge-type", "ci-fix"} {
		r.WaitStatus(t, project+":"+name+"/02", "claimed")
	}
	run := func(dir string, args ...string) (string, error) {
		out, _, err := git.Run(dir, git.NonInteractiveEnv(), args...)
		return out, err
	}
	repo := r.Repo()
	rev := func(dir, ref string) string {
		out, err := run(dir, "rev-parse", "-q", "--verify", ref)
		if err != nil {
			return ""
		}
		return strings.TrimSpace(out)
	}

	// merge-type: a claimed merge ticket and a feature worktree with an uncommitted file.
	found, err := git.FindRepo(repo)
	if err != nil {
		t.Fatal(err)
	}
	wts, err := git.ListWorktrees(*found)
	if err != nil {
		t.Fatal(err)
	}
	var mergeWT string
	for _, wt := range wts {
		if wt.Branch == "merge-type" {
			mergeWT = wt.Path
		}
	}
	if mergeWT == "" {
		t.Fatalf("merge-type has no feature worktree in: %+v", wts)
	}
	if dirty, err := run(mergeWT, "status", "--porcelain"); err != nil || !strings.Contains(dirty, "uncommitted.txt") {
		t.Errorf("merge-type worktree status = %q, %v; want uncommitted.txt", dirty, err)
	}

	// remote shapes: the bare origin, read as the project repo sees it.
	bare := r.Output.Origin
	local := func(b string) string { return rev(repo, "refs/heads/"+b) }
	origin := func(b string) string { return rev(bare, "refs/heads/"+b) }
	if origin("remote-branch-deleted") != "" {
		t.Error("remote-branch-deleted is still on origin")
	}
	if rev(repo, "refs/remotes/origin/remote-branch-deleted") == "" {
		t.Error("remote-branch-deleted has no stale remote-tracking ref")
	}
	if origin("remote-ahead") == local("remote-ahead") || rev(repo, "refs/remotes/origin/remote-ahead") != origin("remote-ahead") {
		t.Error("remote-ahead: origin should hold a commit the local branch lacks, and be fetched")
	}
	if rev(repo, "refs/remotes/origin/fetch-moved-ref") != local("fetch-moved-ref") || origin("fetch-moved-ref") == local("fetch-moved-ref") {
		t.Error("fetch-moved-ref: the tracking ref should be stale against origin")
	}
	if origin("push-refused") == "" || origin("ci-fix") == "" {
		t.Error("push-refused and ci-fix should be pushed to origin")
	}

	// answered-during-pause: the latest question has an answer.
	paths, _ := filepath.Glob(filepath.Join(r.Root(), "data", "gx", "tickets", "*", "answered-during-pause", "issues", "01-*.md"))
	if len(paths) != 1 {
		t.Fatalf("answered-during-pause ticket files = %v", paths)
	}
	events, err := ticketlog.ReadLog(paths[0])
	if err != nil || !ticketlog.AnsweredLatest(events) {
		t.Errorf("answered-during-pause log = %+v (err %v), want an answered question", events, err)
	}

	// Seam 3: seeding pushes are not logged, a refused push is.
	if pushes, err := ghfake.ReadPushLog(bare); err != nil || len(pushes) != 0 {
		t.Fatalf("push log before any push = %+v, %v", pushes, err)
	}
	refusedNew := rev(repo, "refs/heads/main")
	refusedOld := origin("push-refused")
	if _, err := run(repo, "push", "origin", "main:push-refused", "--force"); err == nil {
		t.Fatal("the push to push-refused was accepted")
	}
	if _, err := run(repo, "push", "origin", "merge-type"); err != nil {
		t.Fatal(err)
	}
	pushes, err := ghfake.ReadPushLog(bare)
	if err != nil || len(pushes) != 2 {
		t.Fatalf("push log = %+v, %v; want a refused and an accepted push", pushes, err)
	}
	if !pushes[0].Refused || pushes[0].Ref != "refs/heads/push-refused" || pushes[0].New != refusedNew || pushes[0].Old != refusedOld {
		t.Errorf("first push = %+v, want the refused push-refused update", pushes[0])
	}
	if pushes[1].Refused || pushes[1].Ref != "refs/heads/merge-type" {
		t.Errorf("second push = %+v, want an accepted merge-type push", pushes[1])
	}
}
