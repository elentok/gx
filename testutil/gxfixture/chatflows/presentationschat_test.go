package chatflows

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	wireprogress "github.com/elentok/gx/server/wire/progress"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/catalog"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
)

// Large: the page states of the presentations-chat scenario are what a running
// fake and server show, which no smaller test has.
func TestPresentationsChat_ReachesEveryState(t *testing.T) {
	t.Parallel()
	// open starts the scenario and returns its chat, a way to cue its fake and
	// a way to wait for what the server reads of it.
	open := func(t *testing.T) (running, wire.SessionInfo, func(agentfake.Control), func(string, func(wire.SessionInfo) bool)) {
		r := running{fixturetest.Start(t, "presentations-chat")}
		chat := r.Sessions(t)[0]
		meta, err := sessions.ReadMeta(filepath.Join(r.Root(), "data", "gx", "sessions", chat.ID))
		if err != nil {
			t.Fatal(err)
		}
		cue := func(c agentfake.Control) {
			t.Helper()
			if err := agentfake.SendTUIControl(r.Home(), meta.ConversationID, c); err != nil {
				t.Fatal(err)
			}
		}
		wait := func(what string, ok func(wire.SessionInfo) bool) {
			t.Helper()
			var last wire.SessionInfo
			if !testutil.Poll(20*time.Second, 100*time.Millisecond, func() bool {
				last = r.Sessions(t)[0]
				return ok(last)
			}) {
				t.Fatalf("the chat never read %s: status %+v, exit %q", what, last.Status, last.Exit)
			}
		}
		return r, chat, cue, wait
	}
	state := func(want string) func(wire.SessionInfo) bool {
		return func(s wire.SessionInfo) bool { return s.Status.State == want }
	}
	exited := func(how string) func(wire.SessionInfo) bool {
		return func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited && s.Exit == how }
	}

	t.Run("working, steps, subagent, question, crashed", func(t *testing.T) {
		t.Parallel()
		r, chat, cue, wait := open(t)
		wait("idle", state(wire.SessionIdle))

		const message = "Make the last slide shorter."
		r.Web(t).Post(t, "/v1/sessions/prompt", wire.SessionPromptRequest{ID: chat.ID, Text: message})
		shown := func() string {
			raw, err := json.Marshal(r.Chat(t, chat.ID))
			if err != nil {
				t.Fatal(err)
			}
			return string(raw)
		}
		if !testutil.Poll(20*time.Second, 100*time.Millisecond, func() bool { return strings.Contains(shown(), message) }) {
			t.Fatalf("the chat never showed the message: %s", shown())
		}
		// The fake handles keys and cues in one loop, so once it takes a cue the
		// prompt's turn has written any reply it was going to.
		cue(agentfake.Control{Action: agentfake.ActionStopDescendants})
		if got := shown(); strings.Contains(got, "Sure, here is a short answer.") {
			t.Fatalf("a plain message was answered, want its turn held: %s", got)
		}
		wait("working", state(wire.SessionWorking))
		cue(agentfake.Control{Action: agentfake.ActionFinish})
		wait("idle after the cue", state(wire.SessionIdle))

		// The call `gx agent progress start` makes inside the chat.
		res, err := apiclient.New(r.Socket).Sessions.StartProgress(t.Context(),
			wireprogress.ProgressStartRequest{ID: chat.ID, Steps: []string{"Read", "Edit"}})
		if err != nil || res.Refused {
			t.Fatalf("progress start = %+v, %v", res, err)
		}
		wait("a step list", func(s wire.SessionInfo) bool {
			return s.Progress != nil && len(s.Progress.Steps) == 2 && s.Progress.Steps[0].Name == "Read"
		})

		const subagent = "Survey the slides"
		cue(agentfake.Control{Action: agentfake.ActionToolUse, ToolCalls: []agentfake.ToolCall{
			{Name: "Agent", Input: map[string]any{"description": subagent, "subagent_type": "Explore", "prompt": subagent}},
		}})
		if !testutil.Poll(20*time.Second, 100*time.Millisecond, func() bool {
			return slices.ContainsFunc(r.Chat(t, chat.ID).Tasks, func(task wire.SessionTask) bool { return task.Label == subagent })
		}) {
			t.Fatalf("the chat never listed the subagent: %s", shown())
		}

		const question = "Which slide goes first?"
		cue(agentfake.Control{Action: agentfake.ActionAskQuestion, Ask: &agentfake.AskCall{
			ToolUseID: "toolu_presentations_ask",
			Questions: []agentfake.AskQuestion{{Header: "Order", Question: question, Options: []agentfake.AskOption{
				{Label: "Intro", Description: "as now"}, {Label: "Summary", Description: "lead with it"},
			}}},
		}})
		if !testutil.Poll(20*time.Second, 100*time.Millisecond, func() bool {
			cards := r.Chat(t, chat.ID).Questions
			return len(cards) == 1 && len(cards[0].Questions) == 1 && strings.Contains(shown(), question)
		}) {
			t.Fatalf("the chat never showed the question card: %s", shown())
		}

		cue(agentfake.Control{Action: agentfake.ActionExit, Code: 1})
		wait("crashed", exited(wire.SessionExitCrashed))
	})

	// The page's clicks send these. The working prompt only holds the chat busy, unlogged.
	for name, tc := range map[string]struct {
		prompt, state, card, saved, reason string
	}{
		"the working prompt":  {prompt: catalog.PresentationsChatWorkingPrompt, state: wire.SessionWorking},
		"the question prompt": {prompt: catalog.PresentationsChatQuestionPrompt, card: "Split the slide"},
		"the save prompt":     {prompt: catalog.PresentationsChatSavePrompt, saved: "Three kinds of work, revised"},
		"the break prompt":    {prompt: catalog.PresentationsChatBreakPrompt, reason: "Slide 3 has no title."},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, chat, cue, wait := open(t)
			wait("idle", state(wire.SessionIdle))

			r.Web(t).Post(t, "/v1/sessions/prompt", wire.SessionPromptRequest{ID: chat.ID, Text: tc.prompt})
			if tc.state != "" {
				wait(tc.state, state(tc.state))
			}
			if tc.card != "" && !testutil.Poll(20*time.Second, 100*time.Millisecond, func() bool {
				cards := r.Chat(t, chat.ID).Questions
				return len(cards) == 1 && strings.Contains(cards[0].Questions[0].Title, tc.card)
			}) {
				t.Fatalf("the chat never showed the question card: %+v", r.Chat(t, chat.ID).Questions)
			}
			if tc.saved != "" && !testutil.Poll(20*time.Second, 100*time.Millisecond, func() bool {
				p, err := apiclient.New(r.Socket).Presentations.Show(t.Context(), "gx:epic")
				return err == nil && p.Slides[3].Title == tc.saved
			}) {
				t.Fatalf("slide 4 never read %q", tc.saved)
			}
			if tc.reason != "" && !testutil.Poll(20*time.Second, 100*time.Millisecond, func() bool {
				p, err := apiclient.New(r.Socket).Presentations.Show(t.Context(), "gx:epic")
				return err == nil && p.Reason == tc.reason
			}) {
				t.Fatalf("the presentation never read the reason %q", tc.reason)
			}
			// The fake takes this cue after the prompt, so its write is done.
			cue(agentfake.Control{Action: agentfake.ActionStopDescendants})
			raw, err := json.Marshal(r.Chat(t, chat.ID).Messages)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := strings.Count(string(raw), tc.prompt), min(1, len(tc.card+tc.saved+tc.reason)); got != want {
				t.Errorf("the chat log shows the prompt %d times, want %d: %s", got, want, raw)
			}
		})
	}

	for prompt, exit := range map[string]string{catalog.PresentationsChatEndPrompt: wire.SessionExitClean, catalog.PresentationsChatCrashPrompt: wire.SessionExitCrashed} {
		t.Run(exit, func(t *testing.T) {
			t.Parallel()
			r, chat, _, wait := open(t)
			wait("idle", state(wire.SessionIdle))
			r.Web(t).Post(t, "/v1/sessions/prompt", wire.SessionPromptRequest{ID: chat.ID, Text: prompt})
			wait(exit, exited(exit))
		})
	}
}
