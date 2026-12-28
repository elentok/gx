package catalog

import (
	"maps"

	"github.com/elentok/gx/testutil/gxfixture/catalog/stages"
)

// The pr-flow-* scenarios of the Create PR stages.
func init() { maps.Copy(Scenarios, stages.Scenarios) }
