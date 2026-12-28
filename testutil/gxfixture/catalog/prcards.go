package catalog

import (
	"maps"

	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/spec/prcards"
)

func init() {
	maps.Copy(Scenarios, map[string]spec.Scenario{
		"pr-screen-no-pr":       prcards.ScreenNoPR(),
		"pr-screen-empty":       prcards.ScreenEmpty(),
		"pr-screen-ci-failing":  prcards.ScreenCIFailing(),
		"pr-flow-open-activity": prcards.OpenActivity(),
		"pr-flow-later-slice":   prcards.LaterSlice(),
		"pr-flow-attach-kinds":  prcards.AttachKinds(),
		"pr-flow-merged-pr":     prcards.MergedPR(),
	})
}
