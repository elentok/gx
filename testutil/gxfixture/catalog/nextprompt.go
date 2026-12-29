package catalog

import (
	"time"

	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/bgtx"
	"github.com/elentok/gx/testutil/gxfixture/imageseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// nextPromptScenario is the design scenario with its Design session open and a
// plain chat, both Working until a test cues them: the chat holds on
// agentfake.ChatSlowMarker and the Design on its hold file, which nothing
// removes. A test ends either turn with agentfake.ActionFinish, and can crash
// the chat with agentfake.ActionExit. The second chat is idle, has images saved
// in it and no pending first prompt, so a Next prompt is accepted there.
func nextPromptScenario() scenario {
	sc := spec.DesignHold()
	sc.Chat = true
	sc.OpenDesigns = []string{project + ":design-epic"}
	// The working chat and the Design read a ring and a cost, as a real one does after a reply.
	sc.Sessions = []spec.SessionSpec{
		{Project: project, Prompt: "Plan the upload retry with me. " + agentfake.ChatSlowMarker, BgSeed: spec.ComposerSonnetUsage("next-chat")},
		{Project: project, Prompt: "hello", ImageSet: imageseed.ChatImages},
	}
	sc.DesignSeeds = map[string]func(time.Time, bgtx.Paths) bgtx.Seed{project + ":design-epic": spec.ComposerSonnetUsage("next-design")}
	return sc
}
