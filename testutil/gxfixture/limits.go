package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/gxfixture/catalog"
	"github.com/elentok/gx/testutil/gxfixture/epicwaiting"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/spec/epicdiff"
	"github.com/elentok/gx/testutil/gxfixture/spec/judgeseed"
)

// limitShapes are the --shape values of a limits scenario. Each builds the
// seeded state from the real clock, so countdowns and "seen … ago" stay right.
var limitShapes = map[string]func(now time.Time) wire.LimitsReport{
	// fresh: both windows received now; the weekly one is amber.
	"fresh": func(now time.Time) wire.LimitsReport {
		return wire.LimitsReport{
			FiveHour: limitWindow(now, 34, 2*time.Hour+10*time.Minute, 0),
			SevenDay: limitWindow(now, 81, 52*time.Hour, 0),
		}
	},
	// stale: both received 3 hours ago.
	"stale": func(now time.Time) wire.LimitsReport {
		return wire.LimitsReport{
			FiveHour: limitWindow(now, 34, 2*time.Hour+10*time.Minute, 3*time.Hour),
			SevenDay: limitWindow(now, 52, 52*time.Hour, 3*time.Hour),
		}
	},
	// past-reset: the 5h reset time is an hour gone.
	"past-reset": func(now time.Time) wire.LimitsReport {
		return wire.LimitsReport{
			FiveHour: limitWindow(now, 34, -time.Hour, 6*time.Hour),
			SevenDay: limitWindow(now, 52, 52*time.Hour, 6*time.Hour),
		}
	},
	// one-window: the weekly window only.
	"one-window": func(now time.Time) wire.LimitsReport {
		return wire.LimitsReport{
			SevenDay: limitWindow(now, 12, 5*24*time.Hour+9*time.Hour, 0),
		}
	},
}

var limitWindow = limitseed.Window

// checkShape resolves --shape before anything starts: "" is the scenario's default.
func checkShape(sc scenario, shape string) (string, error) {
	var def string
	var names []string
	switch {
	case sc.Limits:
		def, names = "fresh", slices.Sorted(maps.Keys(limitShapes))
	case sc.LimitsTimed:
		def, names = limitseed.TimedShapes[0], limitseed.TimedShapes
	case sc.Spend:
		def, names = "normal", slices.Sorted(maps.Keys(spendShapes))
	case sc.LimitBurn:
		def, names = cmp.Or(sc.LimitShape, "menu"), slices.Sorted(maps.Keys(limitseed.Shapes))
	case sc.SchedulesShaped:
		def, names = "list", spec.SchedulesShapes
	case sc.OneOffsPageShaped:
		def, names = spec.OneOffsPageShapes[0], spec.OneOffsPageShapes
	case sc.JudgeShaped:
		def, names = judgeseed.Shapes[0], judgeseed.Shapes
	case sc.RestShaped:
		def, names = spec.RestShapes[0], spec.RestShapes
	case sc.ClaudeLoginShaped:
		def, names = spec.ClaudeLoginShapes[0], spec.ClaudeLoginShapes
	case sc.AppNoticesShaped:
		def, names = spec.AppNoticesShapes[0], spec.AppNoticesShapes
	case sc.EpicDiffShaped:
		def, names = epicdiff.EpicDiffShapes[0], epicdiff.EpicDiffShapes
	case sc.EpicWaitingShaped:
		def, names = epicwaiting.Shapes[0], epicwaiting.Shapes
	case sc.BgProgressShaped:
		def, names = spec.BgProgressShapes[0], spec.BgProgressShapes
	case sc.SubagentsShaped:
		def, names = spec.SubagentsShapes[0], spec.SubagentsShapes
	case sc.OptionPreviewShaped:
		def, names = catalog.OptionPreviewShapes[0], catalog.OptionPreviewShapes
	case sc.ClaimCardsShaped:
		def, names = catalog.ClaimCardsShapes[0], catalog.ClaimCardsShapes
	case sc.TicketWritersShaped:
		def, names = catalog.TicketWritersShapes[0], catalog.TicketWritersShapes
	case sc.DevMode:
		def, names = spec.DevModeShapes[0], spec.DevModeShapes
	case sc.DevBuild:
		def, names = spec.DevBuildShapes[0], spec.DevBuildShapes
	case sc.HostFiles:
		def, names = spec.HostFilesShapes[0], spec.HostFilesShapes
	default:
		if shape != "" {
			return "", fmt.Errorf("--shape only applies to the limits, limits-timed, spend, limit-burn, schedules, one-offs-page, judge, rest, epic-diff, epic-waiting, bg-progress, subagents, option-preview, claim-cards, ticket-writers, dev-mode, dev-build, host-files and app-notices scenarios")
		}
		return "", nil
	}
	if shape == "" {
		return def, nil
	}
	if !slices.Contains(names, shape) {
		return "", fmt.Errorf("unknown shape %q; known: %s", shape, strings.Join(names, ", "))
	}
	return shape, nil
}

// seedLimits writes the limits state file the server loads at start.
func (f *fixture) seedLimits(shape string) error {
	return limits.SeedState(f.stateD, limitShapes[shape](time.Now()))
}
