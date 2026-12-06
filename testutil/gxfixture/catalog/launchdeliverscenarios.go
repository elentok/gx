package catalog

import (
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
)

// launchDeliverScenario is a queued epic with one ticket whose launch prompt the
// fake answers by one knob, under a short launch window so the unattended launch
// gives up in seconds. It is its own scenario because the knob is an env var
// that every agent of a server shares.
func launchDeliverScenario(epicName, window string, knob string, more ...string) scenario {
	return scenario{
		Epics: []epic{{Project: project, Name: epicName, Tickets: []ticket{{ID: "01", Slug: "first", Opts: servertest.TicketOpts{}}}}},
		Queue: []string{project + ":" + epicName},
		Env:   append([]string{knob, "GX_LAUNCH_UNKNOWN_GRACE=" + window}, more...),
	}
}

var (
	// launch-rejected (S6): every launch prompt is answered "Unknown command:",
	// so the launches, the skill refresh and the last launch all fail and the
	// ticket pauses as agent_prompt_stalled.
	// The window must exceed the retype interval, so one retype fits inside it.
	// A 1s window gives each launch the first send and one retype, which keeps
	// the three launches well under the slow-test limit. The transcript proof's
	// grace is three windows (3s), still long enough for the marker to be drawn.
	launchRejected = launchDeliverScenario("launch-rejected-epic", "1s", agentfake.TUIUnknownSkillEnv+"=1", "GX_LAUNCH_RETYPE_EVERY=500ms")
	// launch-undecided (S7): the launch prompt stays in the input box and no
	// Enter lands, so delivery is undecided and nothing is retyped. Each launch
	// waits out the landed check's grace (three windows), so the window is short
	// to keep the two launches under the slow-test limit.
	launchUndecided = launchDeliverScenario("launch-undecided-epic", "500ms", agentfake.TUIUndecidedEnv+"=1")
)
