package catalog

import "github.com/elentok/gx/testutil/gxfixture/spec/splitdesign"

func init() {
	Scenarios["split-design"] = splitdesign.Scenario()
}
