package stages

import (
	"fmt"

	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets/schema"
)

func init() {
	// pr-flow-opening-removed: as pr-flow-opening, with the epic taken off the queue.
	Scenarios["pr-flow-opening-removed"] = withPostStart(opening(), func(env output.PostStartEnv, sc spec.Scenario) error {
		path, err := startPRText(env, sc)
		if err != nil {
			return err
		}
		// A complete epic cannot be queued, so it is queued while the text ticket
		// is open. The unknown blocker keeps any agent off it meanwhile, and the
		// pause keeps the loop from reading that as a deadlock, whose investigate
		// ticket would leave the epic incomplete.
		if err := schema.UpdateTicket(path, func(t *schema.Ticket) { t.BlockedBy = []schema.TicketID{"99"} }); err != nil {
			return err
		}
		if out, err := env.Gx(env.Repo, "server", "queue", "pause"); err != nil {
			return fmt.Errorf("queue pause: %w\n%s", err, out)
		}
		for _, verb := range []string{"add", "remove"} {
			if err := queueVerb(env, sc, verb); err != nil {
				return err
			}
		}
		if out, err := env.Gx(env.Repo, "server", "queue", "resume"); err != nil {
			return fmt.Errorf("queue resume: %w\n%s", err, out)
		}
		return FinishTicket(path)
	})
}
