package catalog

import "github.com/elentok/gx/testutil/gxfixture/spec/marketing"

func init() {
	Scenarios["marketing"] = scenario{AtSeed: marketing.Scenario}
}
