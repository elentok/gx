package spec

import (
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/bgtx"
	"github.com/elentok/gx/tickets"
)

// ComposerFailureSessions are the sessions of the delivery, failure, held-queue,
// question and failed-task states. Each reads a ring and a cost. The two
// question Designs are linked to maps of their own, added to sc.
func ComposerFailureSessions(sc *scenario, longModel string) []sessionSpec {
	for _, m := range []string{ComposerAskIdleMap, ComposerAskBusyMap} {
		sc.Epics = append(sc.Epics, epic{project, m[len(project)+1:], nil})
		sc.EpicMeta[m] = mapMeta(string(tickets.StepChart))
	}
	usage := func(id string) func(time.Time, bgtx.Paths) bgtx.Seed { return ComposerSonnetUsage(id) }
	questions := func(id string) func(time.Time, bgtx.Paths) bgtx.Seed {
		return ComposerWithUsage(id, func(now time.Time, p bgtx.Paths) bgtx.Seed {
			lines := bgtx.NewLines(now, p)
			bgtx.ChatQuestions(lines)
			return lines.Seed()
		})
	}
	// A Design round with a failed task: the amber question wins over the red task.
	questionsAndFailure := ComposerWithUsage("composer-ask-failed", func(now time.Time, p bgtx.Paths) bgtx.Seed {
		lines := bgtx.NewLines(now, p)
		bgtx.Single["claude"].Build(lines)
		bgtx.ChatQuestions(lines)
		return lines.Seed()
	})
	failedTasks := ComposerWithUsage("composer-failed-task", func(now time.Time, p bgtx.Paths) bgtx.Seed {
		lines := bgtx.NewLines(now, p)
		bgtx.Single["claude"].Build(lines)
		return lines.Seed()
	})
	slow := agentfake.ChatSlowMarker + " hello"
	return []sessionSpec{
		{Project: project, Name: "delivery uncertain", Prompt: "hello", Read: true, BgSeed: usage("composer-uncertain"),
			Deliver: &DeliverStep{Action: agentfake.ActionUndecided, Prompt: "/model opus", Kind: wire.DeliveryMaybeSent}},
		{Project: project, Name: "failed session", Prompt: "hello", Read: true, Crash: true, Failure: wire.FailureKindCrashed,
			BgSeed: usage("composer-failed")},
		{Project: project, Name: "held idle", Prompt: "hello", Read: true, Next: ComposerHeldNote, NextHeld: true,
			BgSeed: usage("composer-held-idle")},
		{Project: project, Name: "held working", Prompt: slow, Next: ComposerHeldNote, NextHeld: true, NextImage: true,
			BgSeed: usage("composer-held-working")},
		{Project: project, Name: "waiting idle chat", Prompt: slow, BgTasks: 1, BgSeed: questions("composer-wait-idle"), FinishAfterSeed: true},
		{Project: project, Name: "waiting busy chat", Prompt: slow, BgTasks: 1, BgSeed: questions("composer-wait-busy")},
		{Project: project, Name: "waiting idle design", Prompt: slow, Link: ComposerAskIdleMap, BgTasks: bgtx.Single["claude"].Tasks + 1,
			BgSeed: questionsAndFailure, FinishAfterSeed: true},
		{Project: project, Name: "waiting busy design", Prompt: slow, Link: ComposerAskBusyMap, BgTasks: 1,
			BgSeed: questions("composer-ask-busy")},
		{Project: project, Name: "failed task chat", Prompt: slow, BgTasks: bgtx.Single["claude"].Tasks, BgSeed: failedTasks},
		{Project: project, Name: "working long model", Prompt: slow, Model: longModel, Next: ComposerQueuedNote, NextImage: true,
			Tokens: ComposerNearLimitTokens, BgSeed: ComposerLongModelSeed(longModel)},
	}
}
