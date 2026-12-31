package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/testutil/gxfixture/catalog"
	"github.com/elentok/gx/testutil/gxfixture/epicwaiting"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/spec/chatprogress"
	"github.com/elentok/gx/testutil/gxfixture/spec/epicdiff"
	"github.com/elentok/gx/testutil/gxfixture/spec/inlineimages"
	"github.com/elentok/gx/testutil/gxfixture/spec/judgeseed"
	"github.com/elentok/gx/testutil/gxfixture/spec/oneoffspage"
	"github.com/elentok/gx/testutil/gxfixture/spec/slicepages"
	"github.com/elentok/gx/testutil/gxfixture/spec/standalone"
	"github.com/elentok/gx/testutil/gxfixture/spendlimitseed"
)

// checkShape resolves --shape before anything starts: "" is the scenario's default.
func checkShape(sc scenario, shape string) (string, error) {
	var def string
	var names []string
	switch {
	case sc.Limits:
		def, names = "fresh", slices.Sorted(maps.Keys(limitseed.ReportShapes))
	case sc.LimitsTimed:
		def, names = limitseed.TimedShapes[0], limitseed.TimedShapes
	case sc.SpendLimit:
		def, names = spendlimitseed.Shapes[0], spendlimitseed.Shapes
	case sc.Spend:
		def, names = "normal", slices.Sorted(maps.Keys(spendShapes))
	case sc.LimitBurn:
		def, names = cmp.Or(sc.LimitShape, "menu"), slices.Sorted(maps.Keys(limitseed.Shapes))
	case sc.SchedulesShaped:
		def, names = "list", spec.SchedulesShapes
	case sc.OneOffsPageShaped:
		def, names = oneoffspage.OneOffsPageShapes[0], oneoffspage.OneOffsPageShapes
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
	case sc.CleanupListShaped:
		def, names = standalone.CleanupListShapes[0], standalone.CleanupListShapes
	case sc.SlicePagesShaped:
		def, names = slicepages.Shapes[0], slicepages.Shapes
	case sc.ChatProgressShaped:
		def, names = chatprogress.Shapes[0], chatprogress.Shapes
	case sc.BgProgressShaped:
		def, names = spec.BgProgressShapes[0], spec.BgProgressShapes
	case sc.SubagentsShaped:
		def, names = spec.SubagentsShapes[0], spec.SubagentsShapes
	case sc.OptionPreviewShaped:
		def, names = catalog.OptionPreviewShapes[0], catalog.OptionPreviewShapes
	case sc.ChatQuestionsShaped:
		def, names = catalog.ChatQuestionsShapes[0], catalog.ChatQuestionsShapes
	case sc.ClaimCardsShaped:
		def, names = catalog.ClaimCardsShapes[0], catalog.ClaimCardsShapes
	case sc.TicketWritersShaped:
		def, names = catalog.TicketWritersShapes[0], catalog.TicketWritersShapes
	case sc.InlineImagesShaped:
		def, names = inlineimages.Shapes[0], inlineimages.Shapes
	case sc.DevMode:
		def, names = spec.DevModeShapes[0], spec.DevModeShapes
	case sc.DevBuild:
		def, names = spec.DevBuildShapes[0], spec.DevBuildShapes
	case sc.HostFiles:
		def, names = spec.HostFilesShapes[0], spec.HostFilesShapes
	default:
		if shape != "" {
			return "", fmt.Errorf("--shape only applies to the limits, limits-timed, spend-limit, spend, limit-burn, schedules, one-offs-page, judge, rest, epic-diff, epic-waiting, slice-pages, bg-progress, cleanup-list, subagents, option-preview, chat-questions, claim-cards, ticket-writers, inline-images, dev-mode, dev-build, host-files, claude-login, app-notices and chat-progress scenarios")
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
func (f *fixture) seedLimits(shape string, now time.Time) error {
	return limits.SeedState(f.stateD, limitseed.ReportShapes[shape](now))
}
