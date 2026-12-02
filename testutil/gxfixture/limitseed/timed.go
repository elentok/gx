package limitseed

import (
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/readfake"
)

// TimedShapes are the --shape values of the limits-timed scenario; the first is
// the default.
var TimedShapes = []string{"fresh", "no-number", "fail-claude", "fail-both", "no-codex", "plus", "hang", "high"}

// Timed is the state of a limits-timed shape: the stored numbers and what the
// reading fakes answer next.
type Timed struct {
	// ReadAt is when the seeded numbers were read and last attempted; zero
	// means nothing is seeded.
	ReadAt time.Time
	Claude wire.LimitsReport
	Codex  map[string][]wire.LimitSample
	// Control gives other numbers than the seed, so a reading shows.
	Control readfake.Control
}

const timedReadAgo = 2 * time.Minute

// NewTimed builds a shape from the real clock.
func NewTimed(shape string, now time.Time) Timed {
	provider := func(fiveHour, weekly float64) readfake.Provider {
		return readfake.Provider{FiveHour: &fiveHour, Weekly: &weekly}
	}
	both := func(mode string) readfake.Control {
		p := readfake.Provider{Mode: mode}
		return readfake.Control{Claude: p, Codex: p}
	}
	control := readfake.Control{Claude: provider(12, 50), Codex: provider(8, 25)}
	if shape == "no-number" {
		return Timed{Control: both(readfake.ModeLoggedOut)}
	}

	readAt := now.Add(-timedReadAgo)
	fiveReset, weekReset := now.Add(2*time.Hour+10*time.Minute), now.Add(52*time.Hour)
	claudeFiveReset := 2*time.Hour + 10*time.Minute
	switch shape {
	case "fail-claude":
		control.Claude = readfake.Provider{Mode: readfake.ModeLoggedOut}
	case "fail-both":
		control = both(readfake.ModeLoggedOut)
	case "hang":
		control = both(readfake.ModeHang)
	case "plus":
		claudeFiveReset = -time.Hour
		control.Claude.FiveHour, control.Codex.FiveHour = nil, nil
	case "high":
		control.Claude = provider(12, 90)
	}
	return Timed{
		ReadAt: readAt,
		Claude: wire.LimitsReport{
			FiveHour: Window(now, 34, claudeFiveReset, timedReadAgo),
			SevenDay: Window(now, 81, weekReset.Sub(now), timedReadAgo),
		},
		Codex: map[string][]wire.LimitSample{
			wire.LimitIDCodex5h:     {sample(wire.LimitIDCodex5h, 20, fiveReset, readAt)},
			wire.LimitIDCodexWeekly: {sample(wire.LimitIDCodexWeekly, 40, weekReset, readAt)},
		},
		Control: control,
	}
}
