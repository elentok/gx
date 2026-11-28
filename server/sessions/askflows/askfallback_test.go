package askflows_test

import (
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
)

// colorDialogTitle is the status message of the color dialog, as claude names
// a question dialog it shows.
const colorDialogTitle = "answer: Which color?"

// block makes the fake wait on waitingFor showing rows, as claude does for a
// dialog the hook did not catch.
func (f askFixture) block(t *testing.T, waitingFor string, rows []string) {
	t.Helper()
	c := agentfake.Control{Action: agentfake.ActionBlock, WaitingFor: waitingFor, Dialog: rows}
	if err := agentfake.SendTUIControl(f.home, f.conv, c); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.esc() })
}

// waitCard polls the chat until a card lists.
func (f askFixture) waitCard(t *testing.T) wire.QuestionCard {
	t.Helper()
	var card wire.QuestionCard
	testutil.WaitFor(t, 10*time.Second, "a card to list", func() bool {
		cards := f.cards(t)
		if len(cards) > 0 {
			card = cards[0]
		}
		return len(cards) > 0
	})
	return card
}

// waitDialog waits until the session waits on message, so the dialog is up and a
// "no card" check after it means something.
func (f askFixture) waitDialog(t *testing.T, message string) {
	t.Helper()
	testutil.WaitFor(t, 10*time.Second, "the session to wait on "+message, func() bool {
		s := f.info(t)
		return s.Status.State == wire.SessionBlocked && s.Status.Message == message
	})
}

// noCardFor polls the chat for a while after the dialog is up: a negative has no
// event to wait for.
func (f askFixture) noCardFor(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(600 * time.Millisecond)
	for time.Now().Before(deadline) {
		if cards := f.cards(t); len(cards) != 0 {
			t.Fatalf("cards = %+v, want none", cards)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// colorCall is a one-question hook call that leaves the color dialog open when
// the hook ends without an answer.
func colorCall() *agentfake.AskCall {
	return &agentfake.AskCall{
		ToolUseID: "toolu_ask",
		Questions: []agentfake.AskQuestion{{Header: "Color", Question: "Which color?", Options: []agentfake.AskOption{{Label: "red"}, {Label: "blue"}}}},
		Dialog:    agentfake.AskDialogRows("Which color?", "red", "blue"),
	}
}

func (f askFixture) sendAsk(t *testing.T, call *agentfake.AskCall) {
	t.Helper()
	if err := agentfake.SendTUIControl(f.home, f.conv, agentfake.Control{Action: agentfake.ActionAskQuestion, Ask: call}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.esc() })
}

func TestAskFallback_ScreenCardListsWhateverLeftTheDialog(t *testing.T) {
	t.Parallel()
	for name, leave := range map[string]func(*testing.T, askFixture){
		// A call with no tool_use_id is one the hook cannot register: it prints
		// nothing and exits.
		"failed hook": func(t *testing.T, f askFixture) {
			call := colorCall()
			call.ToolUseID = ""
			f.sendAsk(t, call)
		},
		"timed-out hook": func(t *testing.T, f askFixture) {
			call := colorCall()
			call.TimeoutMs = 1500
			f.sendAsk(t, call)
			if card := f.waitCard(t); card.ID != "toolu_ask" {
				t.Fatalf("first card = %q, want the hook card", card.ID)
			}
		},
		"no hook": func(t *testing.T, f askFixture) {
			f.block(t, colorDialogTitle, colorCall().Dialog)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := startAskFixture(t, nil)
			leave(t, f)
			f.waitDialog(t, colorDialogTitle)
			var card wire.QuestionCard
			testutil.WaitFor(t, 10*time.Second, "the screen card to list", func() bool {
				cards := f.cards(t)
				if len(cards) != 1 || cards[0].ID == "toolu_ask" {
					return false
				}
				card = cards[0]
				return true
			})
			if card.Source != wire.CardSourceClaudeDialog || !card.Fallback || len(card.Questions) != 1 {
				t.Fatalf("card = %+v", card)
			}
			q := card.Questions[0]
			if q.Title != "Which color?" || q.Note != "" || len(q.Options) != 3 || q.Options[0].Label != "red" || !q.Options[2].Text {
				t.Errorf("question = %+v", q)
			}
		})
	}
}

func TestAskFallback_PickerAndPermissionPromptListNoCard(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		waitingFor string
		rows       []string
	}{
		"picker":     {"dialog open", []string{"Select a thing", "❯ 1. One", "  2. Two", "Esc to cancel"}},
		"permission": {"permission prompt", agentfake.AskDialogRows("Which color?", "red", "blue")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := startAskFixture(t, nil)
			f.block(t, tc.waitingFor, tc.rows)
			f.waitDialog(t, tc.waitingFor)
			f.noCardFor(t)
		})
	}
}

func TestAskFallback_UnreadableLayoutListsNoCard(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	rows := agentfake.AskDialogRows("Which color?", "red", "blue")
	for i, r := range rows {
		if len(r) > 0 && r[0:len("❯")] == "❯" {
			rows[i] = "  " + r[len("❯"):]
		}
	}
	f.block(t, colorDialogTitle, rows)
	f.waitDialog(t, colorDialogTitle)
	f.noCardFor(t)
}

func TestAskFallback_ReleasedDialogListsNoFallbackWhileOpen(t *testing.T) {
	t.Parallel()
	for name, question := range map[string]string{
		"plain": "Which color?",
		// The screen reading drops │, the hook's text keeps it.
		"bar in the question": "Which │ color?",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := startAskFixture(t, nil)
			call := colorCall()
			call.Questions[0].Question = question
			call.Dialog = agentfake.AskDialogRows(question, "red", "blue")
			f.sendAsk(t, call)
			f.waitCard(t)
			if res := f.answer(t, wire.SessionAnswerRequest{Release: true}); res.Refused {
				t.Fatalf("release refused: %+v", res)
			}
			f.waitDialog(t, "answer: "+question)
			f.noCardFor(t)
		})
	}
}
