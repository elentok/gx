package prflow_test

import (
	"testing"

	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
)

// A fix ticket could push the epic branch before the person chooses "Push again".
func TestRebasePush_HoldsPRFixTicketsUntilCleared(t *testing.T) {
	fixes := []struct {
		name    string
		setup   func(*testing.T, *rigs.PRFlow)
		tickets func(*rigs.PRFlow) []tickets.Ticket
	}{
		{"ci-fix", func(t *testing.T, f *rigs.PRFlow) {
			failingPR(t, f, "sha1", done("build", "FAILURE", 11))
			reran(t, f, "sha1", "11/build")
		}, ciFixTickets},
		{"merge", func(t *testing.T, f *rigs.PRFlow) {
			f.PRBranch(t, "epic.txt")
			f.ConflictingPR(t, "CONFLICTING")
		}, (*rigs.PRFlow).MergeTickets},
	}
	for _, fix := range fixes {
		for _, push := range []string{"refused", "pending"} {
			t.Run(fix.name+"/"+push, func(t *testing.T) {
				f := rigs.StartPRFlow(t, rigs.PRFlowOpts{})
				if err := epicstamp.OverwriteEpicFields(f.EpicDir(), map[string]any{"rebase_push": push}); err != nil {
					t.Fatal(err)
				}
				fix.setup(t, f)
				f.Tick(t)
				f.Tick(t)
				if n := len(fix.tickets(f)); n != 0 {
					t.Fatalf("tickets while the push is %s = %d, want none", push, n)
				}
				if err := epicstamp.ClearEpicFields(f.EpicDir(), "rebase_push"); err != nil {
					t.Fatal(err)
				}
				f.Tick(t)
				if n := len(fix.tickets(f)); n != 1 {
					t.Errorf("tickets after rebase_push cleared = %d, want 1", n)
				}
			})
		}
	}
}
