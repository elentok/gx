package askflows_test

import (
	"context"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

// eventsFromNow is the event stream starting after the server's current state,
// so an update read from it was published after this call.
func (f askFixture) eventsFromNow(t *testing.T) (context.Context, <-chan wire.Event) {
	t.Helper()
	snap, err := f.h.Client.Snapshot(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(f.ctx, 10*time.Second)
	t.Cleanup(cancel)
	evs, err := f.h.Client.Events(ctx, snap.Seq)
	if err != nil {
		t.Fatal(err)
	}
	return ctx, evs
}

// The hold here has no hook process, so no marker changes the session's status:
// every update seen comes from the hold itself.
func TestAskHook_RegisteringAndEndingAHoldPublishAnUpdate(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(t *testing.T, f askFixture, hookGone context.CancelFunc){
		"web answer": func(t *testing.T, f askFixture, _ context.CancelFunc) {
			if res := f.answer(t, wire.SessionAnswerRequest{Answers: []wire.SessionAnswer{{Choice: "1"}}}); res.Refused {
				t.Fatalf("answer refused: %+v", res)
			}
		},
		// Esc ends the hook process, which drops its request.
		"esc": func(_ *testing.T, _ askFixture, hookGone context.CancelFunc) { hookGone() },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := startAskFixture(t, nil)
			ctx, evs := f.eventsFromNow(t)
			hold, hookGone := context.WithCancel(f.ctx)
			done := make(chan struct{})
			t.Cleanup(func() { hookGone(); <-done })
			go func() {
				defer close(done)
				_, _ = f.h.Client.Sessions.AskHold(hold, ops.AskHookRequest{
					Session: f.id, ToolUseID: "toolu_ask",
					Questions: []ops.AskHookQuestion{{Question: "Which color?", Options: []ops.AskHookOption{{Label: "red"}}}},
				}, func() {})
			}()
			servertest.WaitForEvent(ctx, t, evs, wire.EventSessionChanged, f.id)
			if cards := f.cards(t); len(cards) != 1 || cards[0].ID != "toolu_ask" {
				t.Fatalf("cards after the registration update = %+v, want the hook card", cards)
			}

			ctx, evs = f.eventsFromNow(t)
			end(t, f, hookGone)
			servertest.WaitForEvent(ctx, t, evs, wire.EventSessionChanged, f.id)
			if cards := f.cards(t); len(cards) != 0 {
				t.Errorf("cards after the end update = %+v, want none", cards)
			}
		})
	}
}

func TestAskHook_FirstBlockedUpdateAlreadyHasTheCard(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	ctx, evs := f.eventsFromNow(t)
	f.ask(t)
	for {
		servertest.WaitForEvent(ctx, t, evs, wire.EventSessionChanged, f.id)
		if f.info(t).Status.State == wire.SessionBlocked {
			break
		}
	}
	if cards := f.cards(t); len(cards) != 1 || cards[0].ID != "toolu_ask" {
		t.Errorf("cards on the first Blocked update = %+v, want the hook card", cards)
	}
}
