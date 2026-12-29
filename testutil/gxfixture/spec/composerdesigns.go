package spec

import (
	"time"

	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/bgtx"
	"github.com/elentok/gx/tickets"
)

// The epic slugs of the composer-states maps.
const (
	composerIdleSlug       = "composer-idle"
	composerContinueSlug   = "composer-continue"
	composerCountdownSlug  = "composer-countdown"
	composerNoticeSlug     = "composer-notice"
	composerCostOrangeSlug = "composer-cost-orange"
	composerCostRedSlug    = "composer-cost-red"
	composerWorkingSlug    = "composer-working"
	composerAskIdleSlug    = "composer-ask-idle"
	composerAskBusySlug    = "composer-ask-busy"
)

// The maps of ComposerDesigns, one open Design session each.
const (
	ComposerIdleMap      = project + ":" + composerIdleSlug
	ComposerContinueMap  = project + ":" + composerContinueSlug
	ComposerCountdownMap = project + ":" + composerCountdownSlug
	ComposerNoticeMap    = project + ":" + composerNoticeSlug
)

// ComposerAutoAdvanceDelay is the run-end countdown of the composer-states
// scenario. It must outlast a mock check, which loads several states and widths
// one after the other, so it is far longer than the playwright slow limit.
const ComposerAutoAdvanceDelay = "10m"

// The linked Designs of ComposerUsageDesigns, each a map with one session.
const (
	ComposerCostOrangeMap = project + ":" + composerCostOrangeSlug
	ComposerCostRedMap    = project + ":" + composerCostRedSlug
	ComposerWorkingMap    = project + ":" + composerWorkingSlug
)

// The linked Designs of the question and failed-task sessions of composer-states.
const (
	ComposerAskIdleMap = project + ":" + composerAskIdleSlug
	ComposerAskBusyMap = project + ":" + composerAskBusySlug
)

// addComposerMaps adds a map at the chart step for each slug and returns their
// addresses, in order.
func addComposerMaps(sc *scenario, slugs ...string) []string {
	maps := make([]string, len(slugs))
	for i, slug := range slugs {
		maps[i] = project + ":" + slug
		sc.Epics = append(sc.Epics, epic{project, slug, nil})
		sc.EpicMeta[maps[i]] = mapMeta(string(tickets.StepChart))
	}
	return maps
}

// ComposerHeldNote is the held Next prompt of the held-queue sessions.
const ComposerHeldNote = "Hold this until I say go."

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
	return bgtx.ClaudeReply{Model: costMainModel, Input: 1_000, Output: output, CacheRead: ComposerNearLimitTokens - 1_000}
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
	addComposerMaps(sc, composerCostOrangeSlug, composerCostRedSlug, composerWorkingSlug)
	sc.Sessions = append(sc.Sessions,
		sessionSpec{Project: project, Name: "cost orange", Prompt: "hello", Read: true, Link: ComposerCostOrangeMap, BgSeed: seed(ComposerOrangeOutput)},
		sessionSpec{Project: project, Name: "cost red", Prompt: "hello", Read: true, Link: ComposerCostRedMap, BgSeed: seed(ComposerRedOutput)},
		sessionSpec{Project: project, Name: "working design", Prompt: agentfake.ChatSlowMarker + " hello", Link: ComposerWorkingMap, Next: ComposerQueuedNote, NextImage: true,
			Tokens: ComposerNearLimitTokens, BgSeed: seed(ComposerOrangeOutput)},
	)
}

// ComposerNearLimitTokens is the context reading of the mock states, 128K: an
// orange ring, under the 130K red ceiling.
const ComposerNearLimitTokens = 128_000

// Output tokens that price the long-model Chat (a Sonnet row) and the Continue
// Design (an Opus row) near $6.40. The Go test pins them.
const (
	ComposerLongModelOutput = 590_000
	ComposerContinueOutput  = 320_000
)

// ComposerDesignUsage gives the Continue Design a context reading and a priced
// reply, so its band is whole.
func ComposerDesignUsage(sc *scenario) {
	// The line is appended after the run end, so it has no text: the server would read
	// text as the Design's last message and drop its Continue card.
	usage := func(reply bgtx.ClaudeReply, key string) func(time.Time, bgtx.Paths) bgtx.Seed {
		reply.NoText = true
		return func(now time.Time, _ bgtx.Paths) bgtx.Seed {
			return bgtx.Seed{Lines: []string{reply.Line(key, now.Add(-time.Minute))}}
		}
	}
	// The countdown and notice Designs read a small green ring: a near-limit ring would end their run-end line.
	sc.DesignSeeds = map[string]func(time.Time, bgtx.Paths) bgtx.Seed{
		ComposerIdleMap:      usage(composerSonnetReply(), "composer-idle"),
		ComposerContinueMap:  usage(composerSonnetReply(), "composer-continue"),
		ComposerCountdownMap: usage(composerSmallReply(), "composer-countdown"),
		ComposerNoticeMap:    usage(composerSmallReply(), "composer-notice"),
	}
}

// ComposerSonnetOutput prices composerSonnetReply near $1.84 on the Sonnet row.
// Its context (input plus cache read) is 128K, the reading the mocks show.
const ComposerSonnetOutput = 182_800

func composerSonnetReply() bgtx.ClaudeReply {
	return bgtx.ClaudeReply{Model: costSubModel, Input: 1_000, Output: ComposerSonnetOutput, CacheRead: ComposerNearLimitTokens - 1_000}
}

// composerSmallReply is a cheap reply with a green ring (20K context), for the
// sessions whose run-end line a near-limit ring would end.
func composerSmallReply() bgtx.ClaudeReply {
	return bgtx.ClaudeReply{Model: costSubModel, Input: 1_000, Output: 20_000, CacheRead: 19_000}
}

// ComposerSonnetUsage is a seed of one priced Sonnet reply and no task: a
// session's header then shows a ring and a cost. The id keeps the reply's
// message id apart from the session's other lines.
func ComposerSonnetUsage(id string) func(time.Time, bgtx.Paths) bgtx.Seed {
	return func(now time.Time, _ bgtx.Paths) bgtx.Seed {
		return bgtx.Seed{Lines: []string{composerSonnetReply().Line(id, now.Add(-time.Minute))}}
	}
}

// ComposerWithUsage puts a priced Sonnet reply before the seed's own lines, so a
// session of tasks or questions also reads a ring and a cost, and the seed's own
// last line stays the last.
func ComposerWithUsage(id string, seed func(time.Time, bgtx.Paths) bgtx.Seed) func(time.Time, bgtx.Paths) bgtx.Seed {
	return func(now time.Time, p bgtx.Paths) bgtx.Seed {
		s := seed(now, p)
		s.Lines = append([]string{composerSonnetReply().Line(id, now.Add(-2*time.Minute))}, s.Lines...)
		return s
	}
}

// ComposerLongModelSeed prices the long-model Chat's transcript. The reply names
// the model, as a real one does, so the footer keeps the long name.
func ComposerLongModelSeed(model string) func(time.Time, bgtx.Paths) bgtx.Seed {
	return func(now time.Time, _ bgtx.Paths) bgtx.Seed {
		r := bgtx.ClaudeReply{Model: model, Input: 1_000, Output: ComposerLongModelOutput, CacheRead: ComposerNearLimitTokens - 1_000}
		return bgtx.Seed{Lines: []string{r.Line("composer-long", now.Add(-time.Minute))}}
	}
}

// ComposerDesigns opens four Design sessions at the chart step: one idle after a
// plain turn, one idle at a run end with auto-advance off (Continue is
// offered), and two at a run end with auto-advance on (a countdown runs). Every
// one is a gx-driven session, so the Agents page shows it locked.
func ComposerDesigns() scenario {
	sc := scenario{
		Env:            []string{"GX_AUTO_ADVANCE_DELAY=" + ComposerAutoAdvanceDelay},
		ModelFakes:     true,
		Commands:       &agentfake.ProbeConfig{Models: modelSwitchModels()},
		EpicMeta:       map[string]string{},
		DesignByMap:    map[string][]string{},
		AutoAdvanceOff: []string{ComposerIdleMap, ComposerContinueMap},
	}
	sc.OpenDesigns = addComposerMaps(&sc, composerIdleSlug, composerContinueSlug, composerCountdownSlug, composerNoticeSlug)
	for _, m := range sc.OpenDesigns {
		sc.DesignByMap[m] = []string{agentfake.DesignTurnRunEnd}
	}
	sc.DesignByMap[ComposerIdleMap] = []string{agentfake.DesignTurnPlain}
	return sc
}
