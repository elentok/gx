package rebasecard

import (
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/rebaseprogress"
	"github.com/elentok/gx/tickets"
)

func TestDecorate_StatusAndExits(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		state, status string
		exits         int
	}{
		{tickets.RebaseStateRebasing, "Rebasing on main · step 3 of 4", 0},
		{tickets.RebaseStateFailed, "Rebase on main failed", 2},
	} {
		row := wire.EpicListRow{}
		Decorate(&row, Card{State: tc.state, Panel: &rebaseprogress.RebasePanel{Status: tc.status}})
		if row.StatusWords != tc.status || row.RebaseState != tc.state {
			t.Errorf("%s: status = %q, state = %q", tc.state, row.StatusWords, row.RebaseState)
		}
		if len(row.Actions) != tc.exits || (row.Section == wire.SectionNeedsYou) != (tc.exits > 0) {
			t.Errorf("%s: actions = %v, section = %q", tc.state, row.Actions, row.Section)
		}
	}
}
