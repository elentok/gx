package envflows

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

// advisedRows is each advised row's verdict by row id.
func advisedRows(list ops.CleanupList) map[string]string {
	got := map[string]string{}
	for _, row := range list.Rows {
		if row.Advice != nil {
			got[row.ID] = row.Advice.Verdict
		}
	}
	return got
}

var seededAdvice = map[string]string{
	"demo:branch:local-only": ops.CleanupVerdictSafe,
	"demo:worktree:dirty-wt": ops.CleanupAdviceKeep,
}

func TestCleanupListScenario_AdviceOnUnclearBranchAndWorktree(t *testing.T) {
	t.Parallel()
	list, _ := scannedCleanup(t, fixturetest.Start(t, "cleanup-list"))
	if got := advisedRows(list); !maps.Equal(got, seededAdvice) {
		t.Errorf("advised rows = %v, want %v", got, seededAdvice)
	}
}

func TestCleanupListScenario_AgentStaysLiveWithNoAdvice(t *testing.T) {
	t.Parallel()
	r := fixturetest.Start(t, "cleanup-list")
	scannedCleanup(t, r)
	r.Web(t).Post(t, "/v1/cleanup/agent", ops.CleanupWriteRequest{Project: "demo"})
	if !testutil.Poll(min(30*time.Second, r.BudgetLeft()), 50*time.Millisecond, func() bool {
		return agentfake.FileExists(r.HoldFile + agentfake.StartedSuffix)
	}) {
		t.Fatal("the cleanup agent never started")
	}
	// Without the hold the agent's turn ends on its own.
	if !agentfake.FileExists(r.HoldFile) {
		t.Fatal("the fixture does not hold the cleanup agent")
	}
	list, _ := scannedCleanup(t, r)
	i := slices.IndexFunc(list.Projects, func(p ops.CleanupProject) bool { return p.Project == "demo" })
	if i < 0 || list.Projects[i].AgentTicket != "demo:one-offs/01" {
		t.Errorf("projects = %+v, want demo's cleanup agent live", list.Projects)
	}
	if got := r.TicketStatus(t, "demo:one-offs/01"); got != "claimed" {
		t.Errorf("the one-off is %q, want claimed", got)
	}
	if got := advisedRows(list); !maps.Equal(got, seededAdvice) {
		t.Errorf("advised rows = %v, want only the seeded %v", got, seededAdvice)
	}
}
