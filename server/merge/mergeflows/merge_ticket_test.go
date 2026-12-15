package mergeflows_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/runnerfake"
)

// mergeTurn is what a merge agent saw on one turn.
type mergeTurn struct {
	prompt          *servertest.Turn
	branch          string
	iterationBranch string
}

// newMergeFixture runs a hand-placed merge ticket 01 in an epic whose feature
// branch exists. report is the iteration status the agent writes on turn n.
func newMergeFixture(t *testing.T, report func(n int) string, cfgOpts ...func(*server.Config)) (f *schedFixture, turns func() []mergeTurn) {
	t.Helper()
	return newMergeFixtureWith(t, func(_ *schedFixture, _ string, n int) string { return report(n) }, cfgOpts...)
}

// newMergeFixtureWith is newMergeFixture whose agent also works in its cwd on
// turn n before reporting; an empty report writes none.
func newMergeFixtureWith(t *testing.T, turn func(f *schedFixture, cwd string, n int) string, cfgOpts ...func(*server.Config)) (f *schedFixture, turns func() []mergeTurn) {
	t.Helper()
	return newFeatureTicketFixture(t, "merge", turn, cfgOpts...)
}

// newFeatureTicketFixture is newMergeFixtureWith for any ticket type that runs
// in the feature worktree.
func newFeatureTicketFixture(t *testing.T, typ string, turn func(f *schedFixture, cwd string, n int) string, cfgOpts ...func(*server.Config)) (f *schedFixture, turns func() []mergeTurn) {
	t.Helper()
	var mu sync.Mutex
	var seen []mergeTurn
	var agentTurn func(f *schedFixture, p *servertest.Turn, _ string)
	if turn != nil {
		agentTurn = func(f *schedFixture, p *servertest.Turn, _ string) {
			mu.Lock()
			seen = append(seen, mergeTurn{
				prompt:          p,
				branch:          gitOut(t, p.Cwd, "branch", "--show-current"),
				iterationBranch: strings.TrimSpace(f.Git(t, "branch", "--list", "ralph-loop/*")),
			})
			n := len(seen)
			mu.Unlock()
			report := turn(f, p.Cwd, n)
			if report == "" {
				return
			}
			reportIteration(t, f.TicketFile(t, "01"), report)
		}
	}
	f = newSchedFixture(t, map[string]servertest.TicketOpts{"01": {Type: typ}}, agentTurn, cfgOpts...)
	// One commit of its own, so the epic completes unmerged and keeps its worktree.
	commitOnBranch(t, f.Repo, schedEpic)
	// Merging the epic is not this ticket's concern.
	servertest.SetProjectRepoNoAutoMerge(t, f.Store, "proj", f.Repo)
	return f, func() []mergeTurn {
		mu.Lock()
		defer mu.Unlock()
		return append([]mergeTurn(nil), seen...)
	}
}

func (f *schedFixture) featureWorktree(t *testing.T) string {
	t.Helper()
	return f.FeatureWorktree(t)
}

func (f *schedFixture) assertFeatureKept(t *testing.T, when string) {
	t.Helper()
	f.AssertFeatureKept(t, when)
}

// Large: a merge ticket could run outside the feature worktree or lose it when done, which needs a real worktree and a real agent turn.
func TestMergeTicket_RunsInTheFeatureWorktreeAndKeepsItWhenDone(t *testing.T) {
	t.Parallel()
	f, turns := newMergeFixture(t, func(int) string { return "finished" })
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "")

	got := turns()
	if len(got) != 1 {
		t.Fatalf("turns = %d, want 1", len(got))
	}
	if want := "/gx-merge --ticket proj:" + schedEpic + "/01"; got[0].prompt.Text != want {
		t.Errorf("prompt = %q, want %q", got[0].prompt.Text, want)
	}
	if want := f.featureWorktree(t); got[0].prompt.Cwd != want {
		t.Errorf("cwd = %s, want the feature worktree %s", got[0].prompt.Cwd, want)
	}
	if got[0].branch != schedEpic {
		t.Errorf("agent ran on branch %q, want %q", got[0].branch, schedEpic)
	}
	if got[0].iterationBranch != "" {
		t.Errorf("iteration branch created for a merge ticket: %s", got[0].iterationBranch)
	}
	if body := servertest.ReadFile(t, f.TicketFile(t, "01")); !strings.Contains(body, "status: done") {
		t.Errorf("ticket not done:\n%s", body)
	}
	f.assertFeatureKept(t, "finish")
}

// A ci-fix ticket runs like a merge ticket, but under gx-ci-fix, and an
// unfixable outcome finishes with no commit without a zero-commit pause.
// Large: an unfixable ci-fix ticket could pause for lack of a commit or run outside the feature worktree, which needs a real worktree and a real agent turn.
func TestCIFixTicket_UnfixableFinishRunsInTheFeatureWorktreeWithoutACommit(t *testing.T) {
	t.Parallel()
	f, turns := newFeatureTicketFixture(t, "ci-fix", func(f *schedFixture, _ string, _ int) string {
		path := f.TicketFile(t, "01")
		body := servertest.ReadFile(t, path)
		if err := os.WriteFile(path, []byte(body+"\n## Resolution\n\nCheck: build\nOutcome: unfixable\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return "finished"
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "")

	got := turns()
	if len(got) != 1 {
		t.Fatalf("turns = %d, want 1", len(got))
	}
	if want := "/gx-ci-fix proj:" + schedEpic + "/01"; got[0].prompt.Text != want {
		t.Errorf("prompt = %q, want %q", got[0].prompt.Text, want)
	}
	if want := f.featureWorktree(t); got[0].prompt.Cwd != want {
		t.Errorf("cwd = %s, want the feature worktree %s", got[0].prompt.Cwd, want)
	}
	if got[0].branch != schedEpic || got[0].iterationBranch != "" {
		t.Errorf("branch = %q, iteration branch = %q; want the epic branch only", got[0].branch, got[0].iterationBranch)
	}
	if body := servertest.ReadFile(t, f.TicketFile(t, "01")); !strings.Contains(body, "status: done") {
		t.Errorf("ticket not done:\n%s", body)
	}
}

// Large: a pause could drop the feature worktree or a reclaim could run elsewhere, which needs a real worktree and a real resume.
func TestMergeTicket_PauseKeepsTheFeatureWorktreeAndReclaimReusesIt(t *testing.T) {
	t.Parallel()
	f, turns := newMergeFixture(t, func(n int) string {
		if n == 1 {
			return "asking"
		}
		return "finished"
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	servertest.WaitForEvent(ctx, t, evs, wire.EventIterationPaused, "proj:"+schedEpic+"/01")
	f.assertFeatureKept(t, "pause")

	// The server holds the paused PTY run, so the resume goes through it.
	if res, err := f.H.Client.Admin.Repair(ctx, "resume", wire.RepairRequest{Address: "proj:" + schedEpic + "/01"}); err != nil || res.Refused {
		t.Fatalf("resume: %+v, %v", res, err)
	}
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "")

	got := turns()
	if len(got) != 2 {
		t.Fatalf("turns = %d, want 2", len(got))
	}
	if got[1].prompt.Cwd != got[0].prompt.Cwd {
		t.Errorf("reclaim ran in %s, want the same feature worktree %s", got[1].prompt.Cwd, got[0].prompt.Cwd)
	}
	f.assertFeatureKept(t, "reclaim")
}

func TestMergeTicket_FailedLaunchKeepsTheFeatureWorktree(t *testing.T) {
	t.Parallel()
	fake := runnerfake.NewRunner()
	fake.SetStartErr(schedEpic+"-iter-01", errors.New("start refused"))
	f, _ := newMergeFixtureWith(t, nil, servertest.WithRunner(fake))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	servertest.WaitForEvent(ctx, t, evs, wire.EventIterationLaunchFailed, "proj:"+schedEpic+"/01")

	f.assertFeatureKept(t, "discard")
}
