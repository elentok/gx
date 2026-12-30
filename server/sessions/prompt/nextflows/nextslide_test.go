package nextflows_test

import (
	"strconv"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/transcript/slidecontext"
)

var (
	slideOne = &wire.SlideContext{Presentation: "talk", Number: 1, ID: "intro", Title: "Intro"}
	slideTwo = &wire.SlideContext{Presentation: "talk", Number: 2, ID: "plan", Title: "Plan"}
)

func block(text string, s *wire.SlideContext) string {
	return slidecontext.Append(text, slidecontext.Slide(*s))
}

func (f fx) send(t *testing.T, text string, slide *wire.SlideContext, next bool) {
	t.Helper()
	res := f.WebPost(t, "/v1/sessions/prompt", wire.SessionPromptRequest{ID: f.ID, Text: text, Slide: slide, SendNext: next})
	if res.Refused {
		t.Fatalf("send %q = %+v", text, res)
	}
}

func (f fx) idleAndHeld(t *testing.T) {
	t.Helper()
	f.HoldNext(t)
	servertest.Report(t, f.Conv, agentfake.Control{State: "idle"})
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.Promptable() })
}

func (f fx) waitTyped(t *testing.T, text string) {
	t.Helper()
	servertest.WaitForSubmitted(t, f.Conv, strconv.Quote(text)+"\n")
}

func TestNextSlide_EachSendIsTypedWithItsOwnBlock(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		slides [2]*wire.SlideContext
		want   string
	}{
		"two slides": {[2]*wire.SlideContext{slideOne, slideTwo}, block("first", slideOne) + "\n\n" + block("second", slideTwo)},
		"one slide":  {[2]*wire.SlideContext{slideOne, nil}, block("first", slideOne) + "\n\nsecond"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := start(t)
			f.GoWorking(t)
			f.send(t, "first", tc.slides[0], true)
			f.send(t, "second", tc.slides[1], true)
			servertest.Report(t, f.Conv, agentfake.Control{State: "idle"})
			f.waitTyped(t, tc.want)
			if got := f.waitSent(t, 1); got[0].Text != "first\n\nsecond" {
				t.Errorf("history = %q, want the words only", got[0].Text)
			}
		})
	}
}

func TestNextSlide_ALoneSendKeepsItsSlide(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.GoWorking(t)
	f.send(t, "only", slideOne, true)
	servertest.Report(t, f.Conv, agentfake.Control{State: "idle"})
	f.waitTyped(t, block("only", slideOne))
}

func TestNextSlide_ABoxSendTakesTheSlidesAlong(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.GoWorking(t)
	f.send(t, "first", slideOne, true)
	f.idleAndHeld(t)
	f.send(t, "second", slideTwo, false)
	f.waitTyped(t, block("first", slideOne)+"\n\n"+block("second", slideTwo))
	if got := f.waitSent(t, 1); got[0].Text != "first\n\nsecond" {
		t.Errorf("history = %q, want the words only", got[0].Text)
	}
}

func TestNextSlide_SendNowTypesTheStoredSlides(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.GoWorking(t)
	f.send(t, "now", slideTwo, true)
	f.idleAndHeld(t)
	if res := f.nextOp(t, ops.NextOpSendNow); res.Refused {
		t.Fatalf("send now = %+v", res)
	}
	f.waitTyped(t, block("now", slideTwo))
}
