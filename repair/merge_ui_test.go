package repair_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/repair"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
)

const mergeAddr = "proj:epic-a/01"

// conflictedIteration leaves ticket 01 paused on a merge conflict whose
// iteration commit (agent.txt) conflicts with a commit on the feature branch,
// and returns the feature worktree.
func conflictedIteration(t *testing.T) (*servertest.Harness, string, string) {
	t.Helper()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store)
	_, ticketPath := servertest.LeaveIteration(t, h, store, repo, "herdr")
	_ = os.Remove(filepath.Join(h.StateDir, "runs.json"))
	pause := "status: paused\npause_reason: " + string(events.MergeConflict)
	testutil.WriteFile(t, filepath.Dir(ticketPath), filepath.Base(ticketPath), strings.Replace(servertest.ReadFile(t, ticketPath), "status: claimed", pause, 1))
	wtDir, err := deps.DefaultDeps().WorktreeDir(repo)
	if err != nil {
		t.Fatal(err)
	}
	feature := filepath.Join(wtDir, "epic-a")
	testutil.WriteFile(t, feature, "agent.txt", "someone else's work")
	testutil.CommitAll(t, feature, "other work")
	return h, ticketPath, feature
}

func mergeOutcome(t *testing.T, res wire.RepairResult) string {
	t.Helper()
	var out repair.MergeResult
	if err := json.Unmarshal(res.Data, &out); err != nil {
		t.Fatalf("merge data %s: %v", res.Data, err)
	}
	return out.Outcome
}

func pickInProgress(t *testing.T, feature string) bool {
	t.Helper()
	inProgress, err := deps.DefaultDeps().CherryPickInProgress(feature)
	if err != nil {
		t.Fatal(err)
	}
	return inProgress
}

// A web or TUI person has no worktree to resolve a conflict in, so a
// conflicted Merge again is rolled back and refused, never left pending.
func TestRepair_UIMergeAbortsAConflictAndLeavesNothingPending(t *testing.T) {
	t.Parallel()
	h, _, feature := conflictedIteration(t)
	head := servertest.GitOut(t, feature, "rev-parse", "HEAD")
	h.Client.AsTUI()
	for range 2 {
		res, err := h.Client.Admin.Repair(context.Background(), "merge", wire.RepairRequest{Address: mergeAddr})
		if err != nil || !res.Refused || res.Reason != repair.ReasonMergeConflicted {
			t.Fatalf("merge = %+v, %v; want %s", res, err, repair.ReasonMergeConflicted)
		}
		if !strings.Contains(res.Message, "agent.txt") || !strings.Contains(res.Message, "Already merged") {
			t.Errorf("message = %q; want the conflicting file and the Already merged way out", res.Message)
		}
		if pickInProgress(t, feature) || servertest.GitOut(t, feature, "rev-parse", "HEAD") != head {
			t.Fatalf("feature worktree not rolled back")
		}
	}
}

// Already merged closes the ticket without touching the feature branch.
func TestRepair_AlreadyMergedClosesTheTicketWithoutPicking(t *testing.T) {
	t.Parallel()
	h, ticketPath, feature := conflictedIteration(t)
	head := servertest.GitOut(t, feature, "rev-parse", "HEAD")
	res, err := h.Client.Admin.Repair(context.Background(), "merge", wire.RepairRequest{Address: mergeAddr, AlreadyMerged: true})
	if err != nil || res.Refused {
		t.Fatalf("merge = %+v, %v; want marked merged", res, err)
	}
	if got := mergeOutcome(t, res); got != "already-merged" {
		t.Errorf("outcome = %q, want already-merged", got)
	}
	if tk, err := schema.ParseTicket(ticketPath); err != nil || tk.Status != schema.StatusDone {
		t.Errorf("status = %q, %v; want done", tk.Status, err)
	}
	if got := servertest.GitOut(t, feature, "rev-parse", "HEAD"); got != head {
		t.Errorf("feature HEAD moved to %s, want %s", got, head)
	}
}

// A conflicted CLI merge whose pick a person aborted by hand leaves a marker
// that stands for nothing: the next merge clears it instead of refusing.
func TestRepair_MergeClearsAMarkerWhosePickWasAbortedByHand(t *testing.T) {
	t.Parallel()
	h, _, feature := conflictedIteration(t)
	merge := func(req wire.RepairRequest) wire.RepairResult {
		t.Helper()
		req.Address = mergeAddr
		res, err := h.Client.Admin.Repair(context.Background(), "merge", req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := merge(wire.RepairRequest{}); res.Refused || mergeOutcome(t, res) != "conflicted" {
		t.Fatalf("first merge = %+v; want conflicted", res)
	}
	servertest.RunGitIn(t, feature, "cherry-pick", "--abort")

	if res := merge(wire.RepairRequest{}); res.Refused || mergeOutcome(t, res) != "conflicted" {
		t.Fatalf("merge after a hand abort = %+v; want conflicted again, not %s", res, repair.ReasonMergeConflictPending)
	}
	if res := merge(wire.RepairRequest{Abort: true}); res.Refused {
		t.Fatalf("abort = %+v", res)
	}
}
