package prupdateflows

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// startMerge conflicts the PR with trunk and ticks, so an agent takes turn n
// (from 1) in the merge ticket's worktree and then reports report ("" none).
func startMerge(t *testing.T, report string, turn func(f *rigs.PRFlow, n int, cwd string)) *rigs.PRFlow {
	t.Helper()
	var f *rigs.PRFlow
	n := 0
	runner := servertest.NewTurnRunner(func(_, cwd string) {
		n++
		turn(f, n, cwd)
		if report == "" {
			return
		}
		got := f.MergeTickets()
		err := schema.UpdateTicket(got[len(got)-1].Path, func(tk *schema.Ticket) {
			tk.IterationStatus = schema.IterationStatus(report)
			tk.IterationFinishedAt = time.Now()
		})
		if err != nil {
			t.Error(err)
		}
	})
	f = rigs.StartPRFlow(t, rigs.PRFlowOpts{Server: []func(*server.Config){servertest.WithRunner(runner)}})
	// Done, so the claim takes the merge ticket and the epic is all-done after it.
	finishWith(t, f, filepath.Join(f.EpicDir(), "issues", "01-root.md"), "open", "")
	f.PRBranch(t, "epic.txt")
	f.ConflictingPR(t, "CONFLICTING")
	f.Tick(t)
	return f
}

// agentGit is git for an agent's turn, which is not on the test goroutine.
func agentGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, _, err := git.Run(dir, nil, args...)
	if err != nil {
		t.Errorf("git %v: %v", args, err)
	}
	return strings.TrimSpace(out)
}

func resolve(t *testing.T, cwd string) {
	t.Helper()
	agentGit(t, cwd, "rebase", "-q", "-X", "theirs", "origin/main")
}

func waitMergeTicket(t *testing.T, f *rigs.PRFlow, i int, want schema.Status) {
	t.Helper()
	got := f.MergeTickets()
	if len(got) <= i {
		t.Fatalf("merge tickets = %d, want at least %d", len(got), i+1)
	}
	servertest.WaitStatus(t, got[i].Path, want)
}

// Large: gx could close the ticket without pushing, which needs a real agent run and a real origin.
func TestResolvedRebaseIsPushedThoughLocalTrunkIsAhead(t *testing.T) {
	f := startMerge(t, "finished", func(f *rigs.PRFlow, _ int, cwd string) {
		// Local trunk moves past origin's: the rebase is onto origin's.
		agentGit(t, f.Origin.Local, "commit", "-q", "--allow-empty", "-m", "unpushed")
		resolve(t, cwd)
	})
	waitMergeTicket(t, f, 0, schema.StatusDone)
	f.AssertRebased(t)
	assertBlock(t, f, "")
}

// Large: a failed agent could leave a stopped rebase or get a second agent, which needs a real conflicted rebase.
func TestUnfinishedRebasePausesNeedsRebase(t *testing.T) {
	for name, tc := range map[string]struct {
		report string
		turn   func(cwd string)
	}{
		"agent aborted":               {"finished", func(string) {}},
		"stopped mid-rebase silently": {"", func(cwd string) { _, _ = git.RebaseOnto(cwd, "origin/main", "") }},
	} {
		t.Run(name, func(t *testing.T) {
			var dir string
			f := startMerge(t, tc.report, func(_ *rigs.PRFlow, _ int, cwd string) {
				dir = cwd
				tc.turn(cwd)
			})
			remote := originTip(t, f)
			waitMergeTicket(t, f, 0, schema.StatusCancelled)

			reason := assertBlock(t, f, schema.PauseNeedsRebase)
			for _, want := range []string{"agent could not finish the rebase", "retry the rebase"} {
				if !strings.Contains(reason, want) {
					t.Errorf("reason %q lacks %q", reason, want)
				}
			}
			if busy, err := history.RebaseInProgress(dir); err != nil || busy {
				t.Errorf("rebase in progress = %v, %v, want aborted", busy, err)
			}
			f.Tick(t)
			if n := len(f.MergeTickets()); n != 1 {
				t.Errorf("merge tickets = %d, want no second one", n)
			}
			if now := originTip(t, f); now != remote {
				t.Errorf("origin epic-a = %s, want it unmoved at %s", now, remote)
			}
			res, err := f.H.Client.Tickets.EpicMerge(context.Background(), "proj:epic-a")
			if err != nil || res.Refused || res.MergeTicket == "" {
				t.Errorf("retry = %+v, %v; want a new merge ticket", res, err)
			}
		})
	}
}

// Large: a rejected push could keep the unpushed rebase or end the retries, which needs a real origin that moved.
func TestRejectedPushRestoresTheBranchAndTheNextTickRedoesIt(t *testing.T) {
	var before string
	f := startMerge(t, "finished", func(f *rigs.PRFlow, n int, cwd string) {
		if n == 1 {
			before = agentGit(t, cwd, "rev-parse", "HEAD")
			// Someone else pushes while the agent works.
			foreign := agentGit(t, f.Origin.Bare, "commit-tree", "epic-a^{tree}", "-p", "epic-a", "-m", "foreign")
			agentGit(t, f.Origin.Bare, "update-ref", "refs/heads/epic-a", foreign)
		}
		resolve(t, cwd)
	})
	waitMergeTicket(t, f, 0, schema.StatusCancelled)
	assertBlock(t, f, "")
	if now := testutil.GitOutput(t, f.Origin.Local, "rev-parse", "epic-a"); now != before {
		t.Errorf("local epic-a = %s, want it restored to %s", now, before)
	}

	// The watcher skips the epic until the ended run is dropped.
	if !servertest.Poll(30*time.Second, func() bool {
		f.Tick(t)
		return len(tickets.LoadEpicAt(f.EpicDir()).Tickets) == 3
	}) {
		t.Fatal("the next tick never redid the rebase")
	}
	waitMergeTicket(t, f, 1, schema.StatusDone)
	f.AssertRebased(t)
	if log := testutil.GitOutput(t, f.Origin.Bare, "log", "--format=%s", "main..epic-a"); !strings.Contains(log, "foreign") {
		t.Errorf("origin epic-a lost the pushed commit:\n%s", log)
	}
}
