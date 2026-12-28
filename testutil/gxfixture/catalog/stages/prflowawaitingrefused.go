package stages

import "github.com/elentok/gx/testutil/gxfixture/spec"

func init() {
	// pr-flow-awaiting-refused: pr-flow-awaiting, but origin refuses the epic branch.
	sc := spec.PRFlowAwaiting()
	sc.FakeGH.RefusePushes = []string{spec.PRFlowEpic}
	Scenarios["pr-flow-awaiting-refused"] = sc
}
