package catalog

import "github.com/elentok/gx/testutil/gxfixture/spec/slicepages"

func init() {
	sc, _ := slicepages.Scenario(slicepages.Shapes[0])
	sc.SlicePagesShaped = true
	Scenarios["slice-pages"] = sc
}
