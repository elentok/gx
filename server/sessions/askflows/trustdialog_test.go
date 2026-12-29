package askflows_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
)

const trustPrompt = "after the trust dialog"

// atTrustDialog starts a second chat with a first prompt, which stops at the
// trust dialog of the real fake and drops the first key typed at it.
func (f askFixture) atTrustDialog(t *testing.T) (askFixture, wire.QuestionCard) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.home, "require-trust"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := f.h.Client.Sessions.Create(f.ctx, wire.CreateSessionRequest{Project: "proj", Dir: f.dir, Harness: "claude", Prompt: trustPrompt})
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}
	f.id = res.Session.ID
	f.conv, _ = servertest.ReadMeta(t, f.h, f.id)["conversation_id"].(string)
	card := f.waitCard(t)
	if card.Source != wire.CardSourceClaudeDialog || len(card.Questions) != 1 || card.Questions[0].Title != "Trust "+f.dir+"?" {
		t.Fatalf("card = %+v, want the trust card of %s", card, f.dir)
	}
	return f, card
}

// Large: the first prompt could be lost at the trust dialog or typed twice; only a real session start and pty show it.
func TestTrustDialog_TrustAnswersItAndTypesThePromptOnce(t *testing.T) {
	t.Parallel()
	f, card := startAskFixture(t, nil).atTrustDialog(t)
	if res := f.answerCard(t, card, wire.SessionAnswer{Choice: "1"}); res.Refused {
		t.Fatalf("refused: %+v", res)
	}
	testutil.WaitFor(t, 10*time.Second, "the first prompt to be typed", func() bool {
		return strings.Contains(f.input(), trustPrompt)
	})
	// The fake stays busy on a plain prompt until a control ends its turn.
	servertest.WaitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
	if err := agentfake.SendTUIControl(f.home, f.conv, agentfake.Control{Action: agentfake.ActionFinish}); err != nil {
		t.Fatal(err)
	}
	f.waitIdle(t)
	if got := strings.Count(f.input(), trustPrompt); got != 1 {
		t.Errorf("prompt typed %d times, input = %q", got, f.input())
	}
}

func TestTrustDialog_ExitAndDismissEndTheSession(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string]wire.SessionAnswer{"exit": {Choice: "2"}, "dismiss": {}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, card := startAskFixture(t, nil).atTrustDialog(t)
			// Takes the fake's dropped first key, which claude drops only
			// while it loads, long before a person answers.
			f.keys(t, "down")
			testutil.WaitFor(t, 10*time.Second, "the dropped key", func() bool { return f.input() != "" })
			if res := f.answerCard(t, card, answer); res.Refused {
				t.Fatalf("refused: %+v", res)
			}
			servertest.WaitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
			if strings.Contains(f.input(), trustPrompt) {
				t.Errorf("input = %q, want no prompt", f.input())
			}
		})
	}
}
