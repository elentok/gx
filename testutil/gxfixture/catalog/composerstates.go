package catalog

import (
	"fmt"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/imageseed"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// ComposerLongModel is the model name of the session that checks a long name in
// the footer. It sits on the session's meta, so it shows while the session has
// no reply naming a model; it is not a model the picker lists.
//
// The id does not start with "claude-": the page shows only the family of a
// Claude id ("Sonnet"), so a long label needs one it cannot shorten. The
// price table still reads it as a Sonnet.
const ComposerLongModel = "sonnet-4-5-1m-context-extended-thinking-preview"

// ComposerSwitchModel is the model the notice Design is switched to, which the
// fake's model list holds.
const ComposerSwitchModel = "claude-fable-5-2"

// composerStatesScenario holds the states the composer mock checks load:
//   - four Design sessions (see spec.ComposerDesigns): idle, Continue offered,
//     an Auto-advance countdown running, and one whose countdown a model switch
//     stopped. All are gx-driven, so the Agents page shows them locked;
//   - idle Chats: one with a usage reading, one with none, one with a long
//     model name;
//   - a Fix chat, which offers no History;
//   - sessions of every failure and wait state: a delivery-uncertain Chat, a
//     crashed one, held Next prompts (one on an idle Chat the agent can take a
//     prompt on, one on a working Chat), Chats and Designs waiting on an open
//     question (busy and idle), and a working Chat whose task list holds a
//     failed task and a stopped one. The refused send has no server state: a
//     refusal answers a send, so a check makes one (see webui/e2e/CATALOG.md);
//   - a Chat with three images whose last one is gone (a placeholder, the
//     nearest server state to a failed upload; a request abort in the check
//     makes the client-side failure), and a Chat with one tall image.
//
// Later tickets append their states to this builder.
func composerStatesScenario() scenario {
	sc := spec.ComposerDesigns()
	sc.Chat = true
	// A send that ends in the delivery-uncertain card gives up after the grace.
	sc.PromptGrace = "2s"
	spec.ComposerUsageDesigns(&sc)
	spec.ComposerDesignUsage(&sc)
	sc.Sessions = append(sc.Sessions, []spec.SessionSpec{
		{Project: project, Prompt: "hello", ImageSet: imageseed.ComposerThree},
		{Project: project, Name: "tall image", Prompt: "hello", ImageSet: imageseed.ComposerTall},
		{Project: project, Name: "idle chat", Prompt: "hello", Read: true, Tokens: 52_000, BgSeed: spec.ComposerUsageSeed},
		{Project: project, Name: "no usage", Prompt: "hello", Read: true},
		{Project: project, Name: "long model", Prompt: "hello", Read: true, Model: ComposerLongModel,
			Tokens: spec.ComposerNearLimitTokens, BgSeed: spec.ComposerLongModelSeed(ComposerLongModel)},
		{Project: project, Name: "working no usage", Prompt: agentfake.ChatSlowMarker + " hello", Next: spec.ComposerQueuedNote, NextImage: true},
		{Project: project, Name: "fix chat", Prompt: "hello", Read: true, FixOf: project + ":composer-fix/01",
			Tokens: 52_000, BgSeed: spec.ComposerSonnetUsage("composer-fix")},
	}...)
	sc.Sessions = append(sc.Sessions, spec.ComposerFailureSessions(&sc, ComposerLongModel)...)
	sc.PostStart = func(env output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
		return nil, switchNoticeDesign(env)
	}
	return sc
}

// switchNoticeDesign switches the model of the notice Design once its countdown
// runs, which stops the countdown and raises the "Countdown stopped" notice.
func switchNoticeDesign(env output.PostStartEnv) error {
	var id string
	var countdownErr, settleErr error
	if !testutil.Poll(30*time.Second, 100*time.Millisecond, func() bool {
		list, err := env.Sessions()
		if err != nil {
			countdownErr = err
			return false
		}
		for _, s := range list {
			if s.FlowKey == spec.ComposerNoticeMap && s.AutoAdvanceAt != nil {
				id = s.ID
			}
		}
		return id != ""
	}) {
		return fmt.Errorf("composer-states: the notice Design never showed a countdown%s", sessionsErrNote(countdownErr))
	}
	if out, err := env.Gx(env.Repo, "agents", "switch", id, ComposerSwitchModel); err != nil {
		return fmt.Errorf("composer-states: switch %s: %v: %s", id, err, out)
	}
	if !testutil.Poll(60*time.Second, 100*time.Millisecond, func() bool {
		list, err := env.Sessions()
		if err != nil {
			settleErr = err
			return false
		}
		for _, s := range list {
			if s.ID == id {
				return s.Status.State == wire.SessionIdle && s.ModelSwitched
			}
		}
		return false
	}) {
		return fmt.Errorf("composer-states: the notice Design never settled after the switch%s", sessionsErrNote(settleErr))
	}
	return nil
}

// sessionsErrNote names the last error a poll of the session list got, if any.
func sessionsErrNote(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf(" (last session list error: %v)", err)
}
