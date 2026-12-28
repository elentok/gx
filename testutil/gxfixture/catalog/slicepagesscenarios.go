package catalog

import (
	"github.com/elentok/gx/testutil/gxfixture/spec/slicepages"
	"github.com/elentok/gx/testutil/gxfixture/spec/twoslice"
)

func init() {
	sc, _ := slicepages.Scenario(slicepages.Shapes[0])
	sc.SlicePagesShaped = true
	Scenarios["slice-pages"] = sc
	Scenarios["two-slice"] = twoslice.Scenario()
}
