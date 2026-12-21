package chat

import (
	"strings"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/grillround"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/sessions/chat/roundparse"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/transcript"
)

// chatRound is the round the agent's last turn ended with, or nil.
func chatRound(msgs []transcript.ChatMessage) []wire.SessionRoundCard {
	for _, text := range transcript.TrailingAgentTexts(msgs) {
		if grillround.HasMarker(text) {
			return roundparse.RoundCards(text)
		}
	}
	return nil
}

// ChatNext is the run-end line of the agent's last turn, or nil.
func ChatNext(msgs []transcript.ChatMessage, kind agentrunner.Kind, ref FlowRef, final bool) *wire.SessionNext {
	for _, text := range transcript.TrailingAgentTexts(msgs) {
		if a, ok := RunEndNext(text, ref, string(kind), final); ok {
			return &wire.SessionNext{Action: a}
		}
	}
	return nil
}

// RunEndNext is the Actionable a stepped session's run-end line raises:
// Continue in a fresh conversation, or just the line when the flow is at a
// final step.
func RunEndNext(text string, ref FlowRef, agent string, final bool) (wire.SessionActionable, bool) {
	line := grillround.RunEndLine.FindString(text)
	if line == "" {
		return wire.SessionActionable{}, false
	}
	a := wire.SessionActionable{Reason: grillround.RunEndFirstLine(line), Derived: true}
	if !final {
		a.Action = ContinueAction(ref, agent)
		a.DesignContinue = true
	}
	return a, true
}

// FlowRef names the flow a session runs and the identity it runs on: a
// Design's ticket address, a Triage's project. The zero value is a session
// with no flow.
type FlowRef struct {
	Flow tickets.Flow
	Key  string
}

// ContinueAction starts the flow's next step in a fresh conversation: Codex
// resets with /new, Claude with /clear, then the flow's skill. It is nil for a
// session that runs no flow.
func ContinueAction(ref FlowRef, agent string) []string {
	spec, err := tickets.FlowSpecFor(ref.Flow)
	if err != nil {
		return nil
	}
	reset := "/clear"
	if agent == string(harness.Codex) {
		reset = "/new"
	}
	subject := ref.Key
	if ref.Flow == tickets.FlowDesign {
		subject = TicketMap(ref.Key)
	}
	return []string{reset, harness.SkillCommand(agent, spec.Skill, spec.ContinueArg(subject))}
}

// TicketMap is the map address of a ticket address like "project:epic" or
// "project:epic/03": "project:epic". The project stays, so a skill command
// typed with it links the session to the same Design, not to a bare name the
// agent has to guess a project for.
func TicketMap(addr string) string {
	mapAddr, _, _ := strings.Cut(addr, "/")
	return mapAddr
}

// AcceptsKeys reports whether a session in state can be typed into.
func AcceptsKeys(state string) bool {
	return state == wire.SessionWorking || state == wire.SessionIdle || state == wire.SessionBlocked || state == wire.SessionRateLimited
}
