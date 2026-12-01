package judgeseed

import (
	"time"

	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// webPerf, addResults and addReadyEpic are still to build (ticket 31a1a).
func webPerf(ago func(time.Duration) time.Time) spec.Epic {
	return spec.Epic{Project: Project, Name: WebPerf}
}

func addResults(sc *spec.Scenario, ago func(time.Duration) time.Time) {}

func addReadyEpic(sc *spec.Scenario, shape string, now time.Time) {}
