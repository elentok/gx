package ralphloop

import (
	"cmp"
	"fmt"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/supervise"
	"github.com/elentok/gx/tickets/schema"
)

// failBlockedJudge handles a blocked Judge. Nobody answers a Judge, so it writes
// no pause: an error makes the caller stop the agent and count a failed attempt.
// cleared means the block went away and the wait goes on. A Judge that already
// saved its result gets neither, so that it settles as finished.
func failBlockedJudge(d deps.Deps, o OneIteration, p supervise.LaunchParams, st agentrunner.Status) (cleared bool, err error) {
	if !o.PausesAtOnce() {
		now, blocked, err := supervise.RecheckBlocked(d, p)
		if err != nil || !blocked {
			return err == nil, err
		}
		st = now
	}
	t, err := schema.ParseTicket(o.Ticket.Path)
	if err != nil {
		return false, err
	}
	if t.IterationStatus == schema.IterationStatusFinished {
		return false, nil
	}
	if st.Error != "" {
		return false, fmt.Errorf("%s hit an error: %s", p.Label, st.Error)
	}
	return false, fmt.Errorf("%s is blocked on a prompt: %s", p.Label, cmp.Or(st.BlockedReason, "gx did not send it"))
}
