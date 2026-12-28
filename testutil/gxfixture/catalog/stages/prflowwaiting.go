package stages

import (
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

func init() {
	// pr-flow-waiting: the pr-text ticket is open and nothing claims it.
	Scenarios["pr-flow-waiting"] = withPostStart(spec.PRFlowAwaiting(), func(env output.PostStartEnv, sc spec.Scenario) error {
		_, err := startPRText(env, sc)
		return err
	})
}
