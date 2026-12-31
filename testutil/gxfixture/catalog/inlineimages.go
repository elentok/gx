package catalog

import "github.com/elentok/gx/testutil/gxfixture/spec/inlineimages"

func init() {
	sc, _ := inlineimages.Scenario(inlineimages.Shapes[0])
	sc.InlineImagesShaped = true
	Scenarios["inline-images"] = sc
}
