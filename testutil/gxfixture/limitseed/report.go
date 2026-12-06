package limitseed

import (
	"time"

	"github.com/elentok/gx/server/wire"
)

// ReportShapes are the --shape values of the limits scenario. Each builds the
// seeded state from the real clock, so countdowns and "seen … ago" stay right.
var ReportShapes = map[string]func(now time.Time) wire.LimitsReport{
	// fresh: both windows received now; the weekly one is amber.
	"fresh": func(now time.Time) wire.LimitsReport {
		return wire.LimitsReport{
			FiveHour: Window(now, 34, 2*time.Hour+10*time.Minute, 0),
			SevenDay: Window(now, 81, 52*time.Hour, 0),
		}
	},
	// stale: both received 3 hours ago.
	"stale": func(now time.Time) wire.LimitsReport {
		return wire.LimitsReport{
			FiveHour: Window(now, 34, 2*time.Hour+10*time.Minute, 3*time.Hour),
			SevenDay: Window(now, 52, 52*time.Hour, 3*time.Hour),
		}
	},
	// past-reset: the 5h reset time is an hour gone.
	"past-reset": func(now time.Time) wire.LimitsReport {
		return wire.LimitsReport{
			FiveHour: Window(now, 34, -time.Hour, 6*time.Hour),
			SevenDay: Window(now, 52, 52*time.Hour, 6*time.Hour),
		}
	},
	// one-window: the weekly window only.
	"one-window": func(now time.Time) wire.LimitsReport {
		return wire.LimitsReport{
			SevenDay: Window(now, 12, 5*24*time.Hour+9*time.Hour, 0),
		}
	},
}
