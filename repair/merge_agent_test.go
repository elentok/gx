package repair_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/repair"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// mergeFixture is startOverFixture's ticket finished commitless, so a merge
// lands it without any git.
func mergeFixture(t *testing.T, state agentrunner.State) (repair.MergeInput, deps.Deps, *runnerfake.Runner, string, string) {
	t.Helper()
	over, d, runner, label := startOverFixture(t, state)
	_, ticket, err := repair.FindEpicTicket(over.EpicPath, over.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.UpdateTicket(ticket.Path, func(tk *schema.Ticket) {
		tk.IterationStatus, tk.Commitless = schema.IterationStatusFinished, true
	}); err != nil {
		t.Fatal(err)
	}
	cwd := t.TempDir()
	in := repair.MergeInput{EpicPath: over.EpicPath, ID: over.ID, Getwd: func() (string, error) { return cwd, nil }}
	return in, d, runner, label, ticket.Path
}

func TestMerge_ClosesAnIdleOrDoneAgentAfterLanding(t *testing.T) {
	for _, state := range []agentrunner.State{agentrunner.StateIdle, agentrunner.StateDone} {
		t.Run(string(state), func(t *testing.T) {
			in, d, runner, label, _ := mergeFixture(t, state)
			res, _, err := repair.Merge(in, d)
			if err != nil {
				t.Fatalf("Merge: %v", err)
			}
			if res.Warning != "" {
				t.Errorf("warning = %q, want none", res.Warning)
			}
			if _, ok, _ := runner.Find(label); ok {
				t.Error("the agent is still there")
			}
		})
	}
}

// An already-applied range that no single commit holds has no sha to name.
func TestMerge_SummaryWithoutACommitHasNoBrackets(t *testing.T) {
	over, d, _, _ := startOverFixture(t, agentrunner.StateIdle)
	d.RevParse = func(string, string) (string, error) { return "head", nil }
	d.IsAncestor = func(string, string, string) (bool, error) { return false, nil }
	d.PatchesApplied = func(string, string, string, string) (bool, error) { return true, nil }
	d.PatchMatch = func(string, string, string, string) (string, error) { return "", nil }
	d.CherryPickInProgress = func(string) (bool, error) { return false, nil }
	d.MergeLockStateDir = t.TempDir()
	cwd := t.TempDir()
	in := repair.MergeInput{EpicPath: over.EpicPath, ID: over.ID, From: "base", To: "tip",
		Getwd: func() (string, error) { return cwd, nil }}

	res, summary, err := repair.Merge(in, d)
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if res.SHA != "" || !strings.HasSuffix(summary, "already-applied") {
		t.Errorf("SHA = %q, summary = %q; want no sha and no brackets", res.SHA, summary)
	}
}

func TestMerge_RefusesAnEmptyRange(t *testing.T) {
	over, d, _, _ := startOverFixture(t, agentrunner.StateIdle)
	d.RevParse = func(string, string) (string, error) { return "head", nil }
	d.IsAncestor = func(string, string, string) (bool, error) { return false, nil }
	d.PatchesApplied = func(string, string, string, string) (bool, error) { return false, nil }
	d.PatchMatch = func(string, string, string, string) (string, error) { return "", nil }
	d.CherryPickInProgress = func(string) (bool, error) { return false, nil }
	d.CherryPickRange = func(string, string, string) error { return errors.New("empty commit set passed") }
	d.CommitsAhead = func(string, string, string) (int, error) { return 0, nil }
	d.MergeLockStateDir = t.TempDir()
	cwd := t.TempDir()
	in := repair.MergeInput{EpicPath: over.EpicPath, ID: over.ID, From: "tip", To: "tip",
		Getwd: func() (string, error) { return cwd, nil }}

	_, _, err := repair.Merge(in, d)
	var r *repair.RefusalError
	if !errors.As(err, &r) || r.Reason != "empty_range" {
		t.Fatalf("err = %v, want an empty_range refusal", err)
	}
	if !strings.Contains(r.Message, "--from C^ --to C") {
		t.Errorf("message = %q, want it to name --from C^ --to C", r.Message)
	}
	_, ticket, err := repair.FindEpicTicket(over.EpicPath, over.ID)
	if err != nil {
		t.Fatal(err)
	}
	tk, err := schema.ParseTicket(ticket.Path)
	if err != nil {
		t.Fatal(err)
	}
	if tk.Status != schema.StatusClaimed {
		t.Errorf("status = %s, want claimed", tk.Status)
	}
	lockDir, err := merge.MergeLockDirIn(d.MergeLockStateDir, over.EpicPath)
	if err != nil {
		t.Fatal(err)
	}
	if owner, err := merge.ReadMergeLock(lockDir); err != nil || owner != nil {
		t.Errorf("merge lock = %v, %v; want released", owner, err)
	}
}

func TestMerge_RefusesAnAgentItMayNotClose(t *testing.T) {
	cases := map[string]struct {
		state agentrunner.State
		asked bool
	}{
		"working":            {state: agentrunner.StateWorking},
		"blocked":            {state: agentrunner.StateBlocked},
		"idle with question": {state: agentrunner.StateIdle, asked: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			in, d, runner, label, ticketPath := mergeFixture(t, tc.state)
			if tc.asked {
				ask(t, ticketPath)
			}
			_, _, err := repair.Merge(in, d)
			var r *repair.RefusalError
			if !errors.As(err, &r) || r.Reason != repair.ReasonLiveAgentOnTab {
				t.Fatalf("err = %v, want a %s refusal", err, repair.ReasonLiveAgentOnTab)
			}
			assertNoCLIFlag(t, r.Message)
			if _, ok, _ := runner.Find(label); !ok {
				t.Error("the agent was stopped")
			}
		})
	}
}

func TestMerge_IgnoreLiveTabKeepsTheAgent(t *testing.T) {
	in, d, runner, label, _ := mergeFixture(t, agentrunner.StateIdle)
	in.IgnoreLiveTab = true
	if _, _, err := repair.Merge(in, d); err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if _, ok, _ := runner.Find(label); !ok {
		t.Error("the agent was stopped")
	}
}

func TestMerge_ReportsAnAgentItCouldNotClose(t *testing.T) {
	in, d, runner, label, ticketPath := mergeFixture(t, agentrunner.StateIdle)
	runner.SetStopErr(label, errors.New("stop boom"))
	res, summary, err := repair.Merge(in, d)
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if !strings.Contains(res.Warning, "stop boom") || !strings.Contains(summary, "stop boom") {
		t.Errorf("warning = %q, summary = %q; want both to name the failed stop", res.Warning, summary)
	}
	tk, err := schema.ParseTicket(ticketPath)
	if err != nil {
		t.Fatal(err)
	}
	if tk.Status != schema.StatusDone {
		t.Errorf("status = %s, want done", tk.Status)
	}
}

func ask(t *testing.T, ticketPath string) {
	t.Helper()
	if _, err := ticketlog.AppendLog(ticketPath, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, Summary: "which one?"}); err != nil {
		t.Fatal(err)
	}
}

func assertNoCLIFlag(t *testing.T, msg string) {
	t.Helper()
	if strings.Contains(msg, "--") {
		t.Errorf("message = %q, must not name a CLI flag", msg)
	}
}
