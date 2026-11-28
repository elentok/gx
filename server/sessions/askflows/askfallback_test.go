package askflows_test

import (
	"reflect"
	"strconv"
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

// readCardsFor polls the chat for a while and hands each read to check: a
// negative has no event to wait for.
func (f askFixture) readCardsFor(t *testing.T, check func([]wire.QuestionCard)) {
	t.Helper()
	deadline := time.Now().Add(600 * time.Millisecond)
	for time.Now().Before(deadline) {
		check(f.cards(t))
		time.Sleep(50 * time.Millisecond)
	}
}

// noCardFor reads the chat for a while after the dialog is up.
func (f askFixture) noCardFor(t *testing.T) {
	t.Helper()
	f.readCardsFor(t, func(cards []wire.QuestionCard) {
		if len(cards) != 0 {
			t.Fatalf("cards = %+v, want none", cards)
		}
	})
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

var layoutQ = agentfake.AskQuestion{Header: "Layout", Question: "Which layout?", Options: []agentfake.AskOption{
	{Label: "Sidebar", Preview: "AAA-line1\nAAA-line2"},
	{Label: "Stacked", Preview: "BBB-line1"},
	{Label: "Grid", Preview: "CCC-line1"},
}}

const layoutDialogTitle = "answer: Which layout?"

// layoutRows is layoutQ as claude draws it, the first option highlighted.
func layoutRows() []string {
	return []string{
		" ☐ Layout", "", "Which layout?", "",
		"❯ 1. Sidebar     ┌───────────┐",
		"  2. Stacked     │ AAA-line1 │",
		"  3. Grid        │ AAA-line2 │",
		"                 └───────────┘", "",
		"                 Notes: press n to add notes", "",
		"────────────", "  Chat about this", "",
		"Enter to select · ↑/↓ to navigate · n to add notes · Esc to cancel",
	}
}

// wantLayoutCard checks card is layoutQ read off the screen with the option
// highlighted: only that one has a preview.
func wantLayoutCard(t *testing.T, card wire.QuestionCard, highlighted int) {
	t.Helper()
	if card.Source != wire.CardSourceClaudeDialog || !card.Fallback || len(card.Questions) != 1 {
		t.Fatalf("card = %+v", card)
	}
	var want []wire.QuestionCardOption
	for i, o := range layoutQ.Options {
		opt := wire.QuestionCardOption{ID: strconv.Itoa(i + 1), Label: o.Label}
		if i+1 == highlighted {
			opt.Preview = o.Preview
		}
		want = append(want, opt)
	}
	q := card.Questions[0]
	if q.Title != layoutQ.Question || q.Kind != "options" || q.Highlighted != strconv.Itoa(highlighted) || !reflect.DeepEqual(q.Options, want) {
		t.Errorf("question = %+v, want option %d highlighted of %+v", q, highlighted, want)
	}
}

func TestAskFallback_PreviewScreenCardListsWhateverLeftTheDialog(t *testing.T) {
	t.Parallel()
	call := func() *agentfake.AskCall {
		return &agentfake.AskCall{ToolUseID: "toolu_ask", Questions: []agentfake.AskQuestion{layoutQ}, Dialog: layoutRows()}
	}
	for name, leave := range map[string]func(*testing.T, askFixture){
		"failed hook": func(t *testing.T, f askFixture) {
			c := call()
			c.ToolUseID = ""
			f.sendAsk(t, c)
		},
		"timed-out hook": func(t *testing.T, f askFixture) {
			c := call()
			c.TimeoutMs = 1500
			f.sendAsk(t, c)
			if card := f.waitCard(t); card.ID != "toolu_ask" {
				t.Fatalf("first card = %q, want the hook card", card.ID)
			}
		},
		"no hook": func(t *testing.T, f askFixture) {
			f.block(t, layoutDialogTitle, layoutRows())
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := startAskFixture(t, nil)
			leave(t, f)
			f.waitDialog(t, layoutDialogTitle)
			var card wire.QuestionCard
			testutil.WaitFor(t, 10*time.Second, "the screen card to list", func() bool {
				cards := f.cards(t)
				if len(cards) != 1 || cards[0].ID == "toolu_ask" {
					return false
				}
				card = cards[0]
				return true
			})
			wantLayoutCard(t, card, 1)
		})
	}
}

func TestAskFallback_PreviewCardSendsNoKeyAndFollowsTheCursor(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	d := f.openDialog(t, 0, layoutQ)
	first := f.waitCard(t)
	wantLayoutCard(t, first, 1)
	// Reading the card again sends nothing either.
	f.readCardsFor(t, func([]wire.QuestionCard) {})
	d.wantKeys(t)

	// The last Down lands on "Chat about this", which keeps the last preview.
	for _, step := range []struct {
		key         string
		highlighted int
	}{{"down", 2}, {"up", 1}, {"down", 2}, {"down", 3}, {"down", 3}} {
		f.keys(t, step.key)
		var card wire.QuestionCard
		testutil.WaitFor(t, 10*time.Second, "the highlight after "+step.key, func() bool {
			card = f.waitCard(t)
			return card.Questions[0].Highlighted == strconv.Itoa(step.highlighted)
		})
		wantLayoutCard(t, card, step.highlighted)
		if card.ID != first.ID {
			t.Errorf("id = %q after %s, want %q", card.ID, step.key, first.ID)
		}
	}
	d.wantKeys(t, "down", "up", "down", "down", "down")
}

func TestAskFallback_ReleasedPreviewQuestionListsNoCard(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	f.sendAsk(t, &agentfake.AskCall{ToolUseID: "toolu_ask", Questions: []agentfake.AskQuestion{layoutQ}, Dialog: layoutRows()})
	f.waitCard(t)
	if res := f.answer(t, wire.SessionAnswerRequest{Release: true}); res.Refused {
		t.Fatalf("release refused: %+v", res)
	}
	f.waitDialog(t, layoutDialogTitle)
	f.noCardFor(t)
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
