package stages

import (
	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets/schema"
)

func init() {
	// pr-flow-text-failed: every try gave an unusable text, so "PR text failed" is stored.
	Scenarios["pr-flow-text-failed"] = withPostStart(spec.PRFlowAwaiting(), func(env output.PostStartEnv, sc spec.Scenario) error {
		path, err := startPRText(env, sc)
		if err != nil {
			return err
		}
		// Each invalid try forks the next ticket; the last one stores the failure.
		for range prflow.MaxTextTries {
			reason, err := prflow.CheckText(path)
			if err != nil {
				return err
			}
			if err := schema.UpdateTicket(path, func(t *schema.Ticket) { t.Status = schema.StatusCancelled }); err != nil {
				return err
			}
			forked, err := prflow.AfterInvalidText(stageDir(env, sc), path, reason)
			if err != nil || forked == "" {
				return err
			}
			path, err = prTextPath(stageDir(env, sc), forked)
			if err != nil {
				return err
			}
		}
		return nil
	})
}
