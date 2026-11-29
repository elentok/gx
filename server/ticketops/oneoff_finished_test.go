package ticketops_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/runnerfake"
)

func TestFinishedOneOff_CancelAndStartOverRefuseAndStopNoAgent(t *testing.T) {
	t.Parallel()
	for _, status := range []string{"done", "cancelled"} {
		t.Run(status, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			servertest.WriteTicketWith(t, store, "proj", "one-offs", "01", "over", servertest.TicketOpts{Type: "prompt", Status: status})
			servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
			// A file where the archive epic goes makes the sweep's move fail, so the ticket stays.
			testutil.WriteFile(t, filepath.Join(store, "proj"), "one-offs-archived", "")
			fake := runnerfake.NewRunner()
			label := worktree.IterationLabel("one-offs", "01")
			if _, err := fake.Start(agentrunner.StartOptions{Label: label, Epic: "one-offs", Cwd: "/elsewhere"}); err != nil {
				t.Fatal(err)
			}
			fake.SetState(label, agentrunner.StateIdle, "")
			h := servertest.StartWithStore(t, store, servertest.WithRunner(fake))
			path := filepath.Join(store, "proj", "one-offs", "issues", "01-over.md")
			original, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			res, err := h.Client.Tickets.Cancel(ctx, "proj:one-offs/01", true)
			if err != nil || !res.Refused || res.Reason != wire.ReasonTicketDone {
				t.Errorf("cancel = %+v, %v; want %s refusal", res, err, wire.ReasonTicketDone)
			}
			for _, force := range []bool{false, true} {
				res, err := h.Client.Admin.Repair(ctx, "start-over", wire.RepairRequest{Address: "proj:one-offs/01", Reason: "again", Force: force})
				if err != nil || !res.Refused || res.Reason != wire.ReasonTicketDone {
					t.Errorf("start-over force=%v = %+v, %v; want %s refusal", force, res, err, wire.ReasonTicketDone)
				}
			}
			if _, ok, _ := fake.Find(label); !ok {
				t.Error("a refused verb stopped the agent")
			}
			if got, _ := os.ReadFile(path); string(got) != string(original) {
				t.Errorf("ticket changed:\n%s", got)
			}
		})
	}
}
