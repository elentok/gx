package ralphloop

import (
	"os"
	"strings"
	"testing"

	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/internal/fakes"
	"github.com/elentok/gx/ralphloop/ticketops"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/tickets/forkprogress"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/schema"
)

// reportIterationStatus writes iteration_status: value onto the ticket at
// path on every Runner wait of fakeDeps' d for label, simulating the agent's
// own `gx tickets set --iteration-status` call during the iteration. Other
// tickets in a multi-item run are unaffected.
func reportIterationStatus(t *testing.T, d deps.Deps, path, label, value string) {
	t.Helper()
	fakes.OnRunnerWait(d, func(s agentrunner.Session) {
		if s.Label != label {
			return
		}
		if err := ticketops.UpdateTicket(path, func(tk *schema.Ticket) {
			tk.IterationStatus = schema.IterationStatus(value)
		}); err != nil {
			t.Errorf("seeding iteration_status on %s: %v", path, err)
		}
	})
}

// TestRun_AskingReport_PausesWithoutCherryPickEvenWithCommits pins ticket
// 07's ordering invariant: a paused (answer) report is honoured before commit
// counting, merging, or cleanup, so an agent that committed green work and
// then stopped to ask never has that work cherry-picked and marked done while
// the question is unanswered. It also pins ticket 13's pause cleanup: the
// worktree/tab are dropped (the pause may last a weekend, and there's no
// reason to hold them open across it), but the iteration branch itself
// survives — DeleteBranch must never be called — since a resume reattaches
// to it to merge both sides of the answer boundary in one pick.
func TestFinishIteration_AskingReport_PausesWithoutCherryPickEvenWithCommits(t *testing.T) {
	t.Parallel()
	scratchDir, path := finishFixture(t)
	d, _, removed := fakes.FakeDeps()

	cherryPickCalled := false
	d.CherryPickRange = func(dir, fromExclusive, toInclusive string) error {
		cherryPickCalled = true
		return nil
	}
	branchDeleted := false
	d.DeleteBranch = func(repoDir, branch string) error {
		branchDeleted = true
		return nil
	}
	// The default fakeDeps CommitsAhead returns 1: commits are present, which
	// is exactly the case that must not be merged once paused (answer) has been
	// reported.
	reportIterationStatus(t, d, path, "epic-iter-01", string(schema.IterationStatusAsking))

	driveIteration(t, d, scratchDir, path, &fakes.RecordingSink{})

	if cherryPickCalled {
		t.Errorf("CherryPickRange called, want no cherry-pick for an adopted asking report")
	}
	if len(*removed) != 0 {
		t.Errorf("removed worktree branches = %v, want the worktree kept across the pause", *removed)
	}
	if branchDeleted {
		t.Errorf("DeleteBranch called, want the iteration branch to survive the pause for a later resume")
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	fakes.AssertRawPaused(t, string(raw), schema.PauseClassAnswer, schema.PauseSelfReported)
	if strings.Contains(string(raw), "status: done") {
		t.Errorf("ticket must not be marked done after an adopted asking report:\n%s", raw)
	}
	if strings.Contains(string(raw), "commitless: true") {
		t.Errorf("asking adoption must not set commitless:\n%s", raw)
	}
}

func TestFinishIteration_OpenDifferencesFollowOnWithNoCommits(t *testing.T) {
	t.Parallel()
	inherited := forkprogress.Marker{Inherited: []mockmisses.StateKey{{File: "a.html", State: "x"}}}
	followOn := inherited
	followOn.OpenDifferences = true
	for name, c := range map[string]struct {
		marker   *forkprogress.Marker
		dirty    []git.Change
		wantDone bool
	}{
		"clean follow-on":    {&followOn, nil, true},
		"dirty follow-on":    {&followOn, []git.Change{{}}, false},
		"plain fork":         {&inherited, nil, false},
		"no progress marker": {nil, nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			body := ""
			if c.marker != nil {
				body = "## " + forkprogress.Heading + "\n\n" + forkprogress.Section(*c.marker)
			}
			scratchDir, path := blockFixture(t, "implement", body)
			d, _, _ := fakes.FakeDeps()
			d.CommitsAhead = func(string, string, string) (int, error) { return 0, nil }
			d.UncommittedChanges = func(string) ([]git.Change, error) { return c.dirty, nil }
			reportIterationStatus(t, d, path, "epic-iter-01", "finished")

			driveIteration(t, d, scratchDir, path, &fakes.RecordingSink{})

			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("ReadFile: %v", err)
			}
			if !c.wantDone {
				fakes.AssertRawPaused(t, string(raw), schema.PauseClassAnswer, schema.PauseZeroCommit)
				return
			}
			if !strings.Contains(string(raw), "status: done") || !strings.Contains(string(raw), "commitless: true") {
				t.Errorf("want the follow-on done and commitless:\n%s", raw)
			}
		})
	}
}

// TestRun_FinishedReport_ZeroCommits_DoesNotReachDone pins the other half of
// ADR 0019's invariant: an agent's finished report can start a merging but
// never conclude one on its own — the commit count still decides. A finished
// report with nothing merged takes the ordinary zero-commit path instead of
// gx trusting the report into done.
func TestFinishIteration_FinishedReport_ZeroCommits_DoesNotReachDone(t *testing.T) {
	t.Parallel()
	scratchDir, path := finishFixture(t)
	d, _, _ := fakes.FakeDeps()
	d.CommitsAhead = func(dir, fromExclusive, toRef string) (int, error) {
		return 0, nil
	}
	reportIterationStatus(t, d, path, "epic-iter-01", "finished")

	driveIteration(t, d, scratchDir, path, &fakes.RecordingSink{})

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if strings.Contains(string(raw), "status: done") {
		t.Errorf("a finished report with zero commits must not reach done through the report alone:\n%s", raw)
	}
	fakes.AssertRawPaused(t, string(raw), schema.PauseClassAnswer, schema.PauseZeroCommit)
}
