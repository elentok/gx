package askflows_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner/screen"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
)

// blockThenDraw reports Blocked on a permission prompt over a screen with no
// dialog, then draws the dialog with no other event, and returns its card.
func (f askFixture) blockThenDraw(t *testing.T) wire.QuestionCard {
	t.Helper()
	f.block(t, "permission prompt", []string{"thinking"})
	servertest.WaitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool {
		return s.Status.State == wire.SessionBlocked && s.Status.Kind == "permission"
	})
	if cards := f.cards(t); len(cards) != 0 {
		t.Fatalf("cards before the dialog = %+v, want none", cards)
	}
	snap, err := f.h.Client.Snapshot(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(f.ctx, 10*time.Second)
	t.Cleanup(cancel)
	after, err := f.h.Client.Events(ctx, snap.Seq)
	if err != nil {
		t.Fatal(err)
	}
	redraw := agentfake.Control{Action: agentfake.ActionRedraw, Dialog: agentfake.BashPermissionDialog("ls")}
	if err := agentfake.SendTUIControl(f.home, f.conv, redraw); err != nil {
		t.Fatal(err)
	}
	servertest.WaitForEvent(ctx, t, after, wire.EventSessionChanged, f.id)
	return f.waitCard(t)
}

func TestAskDialogSignal_LateDialogGetsACardAndASessionUpdate(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	if card := f.blockThenDraw(t); card.Source != wire.CardSourcePermission {
		t.Fatalf("card = %+v, want a permission card", card)
	}
}

func TestAskDialogSignal_TheCardClearsWhenTheDialogEnds(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(*testing.T, askFixture, wire.QuestionCard){
		"web answer": func(t *testing.T, f askFixture, card wire.QuestionCard) {
			req := wire.SessionAnswerRequest{ID: f.id, Source: card.Source, CardID: card.ID, Answers: []wire.SessionAnswer{{Choice: "1"}}}
			if res, err := f.h.Client.Sessions.Answer(f.ctx, req); err != nil || res.Refused {
				t.Fatalf("answer = %+v, %v", res, err)
			}
		},
		"terminal keys": func(t *testing.T, f askFixture, _ wire.QuestionCard) {
			c := servertest.WaitForHolder(t, filepath.Join(f.h.SessionsDir, f.id))
			attach, err := c.Attach()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = attach.Close() })
			if err := attach.SendKey(screen.Key{Code: screen.KeyEnter}); err != nil {
				t.Fatal(err)
			}
		},
		"screen keys": func(t *testing.T, f askFixture, _ wire.QuestionCard) { f.keys(t, "enter") },
		"cancel":      func(t *testing.T, f askFixture, _ wire.QuestionCard) { f.keys(t, "esc") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := startAskFixture(t, nil)
			end(t, f, f.blockThenDraw(t))
			testutil.WaitFor(t, 10*time.Second, "the card to clear", func() bool { return len(f.cards(t)) == 0 })
		})
	}
}
