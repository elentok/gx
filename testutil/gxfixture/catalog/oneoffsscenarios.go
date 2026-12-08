package catalog

import "github.com/elentok/gx/testutil/gxfixture/spec"

func init() {
	Scenarios["one-offs-page"] = scenario{OneOffsPageShaped: true}
	Scenarios["retro-links"] = spec.RetroLinksScenario()
	Scenarios["retro-links-two-slice"] = spec.RetroLinksTwoSliceScenario()
}
