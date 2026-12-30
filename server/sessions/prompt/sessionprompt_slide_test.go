package prompt_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/drafthistory"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/transcript/slidecontext"
)

var slide = &wire.SlideContext{Presentation: "talk", Number: 3, ID: "plan", Title: "The plan"}

func withSlide(text string) string {
	return slidecontext.Append(text, slidecontext.Slide(*slide))
}

func TestSessionPrompt_ASlideIsTypedAfterTheWords(t *testing.T) {
	t.Parallel()
	underCap := strings.Repeat("a", 32*1024)
	// An empty typed skips the check: the fake cannot record a paste that big.
	for name, tc := range map[string]struct{ text, typed string }{
		"words":         {"fix it", withSlide("fix it")},
		"slash command": {"/cost", "/cost"},
		"at the cap":    {underCap, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := startPromptSession(t)
			res := f.fixture().WebPost(t, "/v1/sessions/prompt", wire.SessionPromptRequest{ID: f.id, Text: tc.text, Slide: slide})
			if res.Refused {
				t.Fatalf("prompt = %+v", res)
			}
			if tc.typed != "" {
				waitForSubmitted(t, f.conv, strconv.Quote(tc.typed)+"\n")
			}
			var items []drafthistory.Item
			servertest.WaitFor(t, 10*time.Second, "a sent entry", func() bool {
				var err error
				items, err = drafthistory.New(f.h.StateDir).List(drafthistory.Sent)
				return err == nil && len(items) == 1
			})
			if items[0].Text != tc.text {
				t.Errorf("history = %q, want the words only", items[0].Text)
			}
		})
	}
}

// Large: a resend after a failed delivery could drop the block, which needs the live server and a pane.
func TestSessionPrompt_AFailedSendHidesTheBlockAndResendsIt(t *testing.T) {
	t.Parallel()
	f := fromPrompt(rigs.StartPromptSessionWith(t, 300*time.Millisecond, servertest.WithEnv(agentfake.ProgramClearNeverEnv+"=1")))
	res := f.fixture().WebPost(t, "/v1/sessions/prompt", wire.SessionPromptRequest{ID: f.id, Text: "fix it", Slide: slide})
	if res.Refused {
		t.Fatalf("prompt = %+v", res)
	}
	failed := func(s wire.SessionInfo) bool { return s.Actionable.Kind == wire.DeliverySendFailed }
	card := waitForSession(f.ctx, t, f.h, f.evs, f.id, failed).Actionable
	if card.CopyText != "fix it" || strings.Contains(card.Reason, "gx-presentation-context") {
		t.Errorf("card = %+v, want no block in the reason or the copy text", card)
	}
	if len(card.Action) != 1 || card.Action[0] != withSlide("fix it") {
		t.Fatalf("action = %q, want the block typed again", card.Action)
	}
	// The TUI's resend: the web offers none on a send-failed card.
	if res, err := f.h.Client.Sessions.RunAction(f.ctx, f.id); err != nil || res.Refused {
		t.Fatalf("resend = %+v, %v", res, err)
	}
	waitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool { return s.Actionable.Kind == "" })
	again := waitForSession(f.ctx, t, f.h, f.evs, f.id, failed).Actionable
	if len(again.Action) != 1 || again.Action[0] != withSlide("fix it") {
		t.Errorf("action after the resend = %q, want the block typed again", again.Action)
	}
}
