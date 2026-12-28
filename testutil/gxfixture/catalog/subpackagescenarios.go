package catalog

import (
	"github.com/elentok/gx/testutil/gxfixture/spec/splitdesign"
	"github.com/elentok/gx/testutil/gxfixture/spec/twoslice"
)

// The scenarios that are each built whole by a spec subpackage.
func init() {
	Scenarios["split-design"] = splitdesign.Scenario()
	Scenarios["two-slice"] = twoslice.Scenario()
}
