package spec

import (
	"time"

	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/bgtx"
	"github.com/elentok/gx/tickets"
)

// The maps of ComposerDesigns, one open Design session each.
const (
	ComposerIdleMap      = project + ":composer-idle"
	ComposerContinueMap  = project + ":composer-continue"
	ComposerCountdownMap = project + ":composer-countdown"
	ComposerNoticeMap    = project + ":composer-notice"
)

// ComposerAutoAdvanceDelay is the run-end countdown of the composer-states
// scenario. It must outlast a mock check, which loads several states and widths
// one after the other, so it is far longer than the playwright slow limit.
const ComposerAutoAdvanceDelay = "10m"

// The linked Designs of ComposerUsageDesigns, each a map with one session.
const (
	ComposerCostOrangeMap = project + ":composer-cost-orange"
	ComposerCostRedMap    = project + ":composer-cost-red"
	ComposerWorkingMap    = project + ":composer-working"
)

// ComposerQueuedNote is the Next prompt of the working Design.
const ComposerQueuedNote = "Then check the empty state too."

// Output tokens of the two priced Design replies: they price near $6 and $16
// on the Opus row, over the default $5 and $15 limits. The Go test pins them.
const (
	ComposerOrangeOutput = 300_000
	ComposerRedOutput    = 800_000
)

// composerCostReply is one priced reply with the given output tokens.
func composerCostReply(output int) bgtx.ClaudeReply {
	return bgtx.ClaudeReply{Model: costMainModel, Input: 1_000, Output: output, CacheRead: 100_000}
}

// ComposerUsageSeed prices an idle Chat's transcript so its band shows the cost.
func ComposerUsageSeed(now time.Time, _ bgtx.Paths) bgtx.Seed {
	return bgtx.Seed{Lines: []string{composerCostReply(20_000).Line("composer-chat", now.Add(-time.Minute))}}
}

// ComposerUsageDesigns adds three Design sessions, linked to their own maps once
// finished: one over the default orange limit, one over the red one, and a
// working one holding a queued note.
func ComposerUsageDesigns(sc *scenario) {
	seed := func(output int) func(time.Time, bgtx.Paths) bgtx.Seed {
		return func(now time.Time, _ bgtx.Paths) bgtx.Seed {
			return bgtx.Seed{Lines: []string{composerCostReply(output).Line("composer-design", now.Add(-time.Minute))}}
		}
	}
	for _, m := range []string{ComposerCostOrangeMap, ComposerCostRedMap, ComposerWorkingMap} {
		sc.Epics = append(sc.Epics, epic{project, m[len(project)+1:], nil})
		sc.EpicMeta[m] = mapMeta(string(tickets.StepChart))
	}
	sc.Sessions = append(sc.Sessions,
		sessionSpec{Project: project, Name: "cost orange", Prompt: "hello", Read: true, Link: ComposerCostOrangeMap, BgSeed: seed(ComposerOrangeOutput)},
		sessionSpec{Project: project, Name: "cost red", Prompt: "hello", Read: true, Link: ComposerCostRedMap, BgSeed: seed(ComposerRedOutput)},
		sessionSpec{Project: project, Name: "working design", Prompt: agentfake.ChatSlowMarker + " hello", Link: ComposerWorkingMap, Next: ComposerQueuedNote, NextImage: true,
			Tokens: ComposerNearLimitTokens, BgSeed: seed(ComposerOrangeOutput)},
	)
}

// ComposerNearLimitTokens is a context reading near the 128K window, an amber ring.
const ComposerNearLimitTokens = 120_000

// Output tokens that price the long-model Chat (a Sonnet row) and the Continue
// Design (an Opus row) near $6.40. The Go test pins them.
const (
	ComposerLongModelOutput = 590_000
	ComposerContinueOutput  = 320_000
)

// ComposerDesignUsage gives the Continue Design a context reading and a priced
// reply, so its band is whole.
func ComposerDesignUsage(sc *scenario) {
	sonnet := func(key string) func(time.Time, bgtx.Paths) bgtx.Seed {
		return func(now time.Time, _ bgtx.Paths) bgtx.Seed {
			return bgtx.Seed{Lines: []string{composerSonnetReply().Line(key, now.Add(-time.Minute))}}
		}
	}
	// The Notice Design is left out: a ring there would end its run-end line, which the notice check needs.
	sc.DesignSeeds = map[string]func(time.Time, bgtx.Paths) bgtx.Seed{
		ComposerIdleMap:     sonnet("composer-idle"),
		ComposerContinueMap: sonnet("composer-continue"),
	}
}

// ComposerSonnetOutput prices composerSonnetReply near $1.84 on the Sonnet row.
// Its context (input plus cache read) is 120K, an amber ring on the 128K window.
const ComposerSonnetOutput = 182_800

func composerSonnetReply() bgtx.ClaudeReply {
	return bgtx.ClaudeReply{Model: costSubModel, Input: 1_000, Output: ComposerSonnetOutput, CacheRead: 119_000}
}

// ComposerLongModelSeed prices the long-model Chat's transcript. The reply names
// the model, as a real one does, so the footer keeps the long name.
func ComposerLongModelSeed(model string) func(time.Time, bgtx.Paths) bgtx.Seed {
	return func(now time.Time, _ bgtx.Paths) bgtx.Seed {
		r := bgtx.ClaudeReply{Model: model, Input: 1_000, Output: ComposerLongModelOutput, CacheRead: 100_000}
		return bgtx.Seed{Lines: []string{r.Line("composer-long", now.Add(-time.Minute))}}
	}
}

// ComposerDesigns opens four Design sessions at the chart step: one idle after a
// plain turn, one idle at a run end with auto-advance off (Continue is
// offered), and two at a run end with auto-advance on (a countdown runs). Every
// one is a gx-driven session, so the Agents page shows it locked.
func ComposerDesigns() scenario {
	maps := []string{ComposerIdleMap, ComposerContinueMap, ComposerCountdownMap, ComposerNoticeMap}
	sc := scenario{
		Env:            []string{"GX_AUTO_ADVANCE_DELAY=" + ComposerAutoAdvanceDelay},
		ModelFakes:     true,
		Commands:       &agentfake.ProbeConfig{Models: modelSwitchModels()},
		EpicMeta:       map[string]string{},
		DesignByMap:    map[string][]string{},
		OpenDesigns:    maps,
		AutoAdvanceOff: []string{ComposerIdleMap, ComposerContinueMap},
	}
	for _, m := range maps {
		sc.Epics = append(sc.Epics, epic{project, m[len(project)+1:], nil})
		sc.EpicMeta[m] = mapMeta(string(tickets.StepChart))
		sc.DesignByMap[m] = []string{agentfake.DesignTurnRunEnd}
	}
	sc.DesignByMap[ComposerIdleMap] = []string{agentfake.DesignTurnPlain}
	return sc
}
