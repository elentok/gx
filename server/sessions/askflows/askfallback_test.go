package askflows_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/transcript"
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

// Large: a failed or timed-out hook could leave the dialog open with no card to answer it; only a real hook process and holder screen show it.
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

// Large: a preview dialog its hook left could list no card or the wrong preview; only a real holder screen shows it.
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

// Large: reading the card could type a key into the dialog, or the card lag behind the cursor; only a real holder records keys and redraws.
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

// loggedLayout is the transcript line of an AskUserQuestion call asking
// question, with layoutQ's options under the given previews.
func loggedLayout(t *testing.T, id, question string, previews ...string) string {
	t.Helper()
	q := layoutQ
	q.Question, q.Options = question, slices.Clone(layoutQ.Options)
	for i := range q.Options {
		q.Options[i].Description = "about " + q.Options[i].Label
		if i < len(previews) {
			q.Options[i].Preview = previews[i]
		}
	}
	line, err := json.Marshal(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{
		"type": "tool_use", "id": id, "name": "AskUserQuestion", "input": map[string]any{"questions": []agentfake.AskQuestion{q}},
	}}}})
	if err != nil {
		t.Fatal(err)
	}
	return string(line)
}

// writeLog appends lines to the session's transcript in one write, so the
// server never reads only some of them.
func (f askFixture) writeLog(t *testing.T, lines ...string) {
	t.Helper()
	path := transcript.PathIn(f.home, f.dir, f.conv)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.WriteString(strings.Join(lines, "\n") + "\n"); err != nil {
		t.Fatal(err)
	}
}

// chatEvent reports whether a chat update of the session arrives within d.
func (f askFixture) chatEvent(t *testing.T, d time.Duration) bool {
	t.Helper()
	return servertest.ChatEventWithin(f.evs, t, "", f.id, d, false)
}

// skipChatEvents reads events until no chat update comes for a while, so a
// later one is news.
func (f askFixture) skipChatEvents(t *testing.T) {
	t.Helper()
	for f.chatEvent(t, 300*time.Millisecond) {
	}
}

// openLayoutCard blocks on the preview dialog with log lines already written,
// and returns the card, which has the one preview on screen.
func openLayoutCard(t *testing.T, logged ...string) (askFixture, wire.QuestionCard) {
	t.Helper()
	f := startAskFixture(t, nil)
	if len(logged) > 0 {
		f.writeLog(t, logged...)
	}
	f.block(t, layoutDialogTitle, layoutRows())
	f.waitDialog(t, layoutDialogTitle)
	card := f.waitCard(t)
	wantLayoutCard(t, card, 1)
	f.skipChatEvents(t)
	return f, card
}

func unusableLayoutLog(t *testing.T) []string {
	t.Helper()
	return []string{
		loggedLayout(t, "toolu_old", layoutQ.Question, "OLD"),
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_old"}]}}`,
		loggedLayout(t, "toolu_other", "Which other layout?", "OTHER"),
	}
}

// Large: the card could miss previews logged after it listed, or take a stale entry's; only a real log watch on disk shows it.
func TestAskFallback_PreviewLogFillsTheScreenCard(t *testing.T) {
	t.Parallel()
	f, first := openLayoutCard(t, unusableLayoutLog(t)...)

	f.writeLog(t, loggedLayout(t, "toolu_now", layoutQ.Question))
	if !f.chatEvent(t, 10*time.Second) {
		t.Fatal("no chat update after the log entry was written")
	}
	card := f.waitCard(t)
	var want []wire.QuestionCardOption
	for i, o := range layoutQ.Options {
		want = append(want, wire.QuestionCardOption{ID: strconv.Itoa(i + 1), Label: o.Label, Description: "about " + o.Label, Preview: o.Preview})
	}
	if got := card.Questions[0].Options; !reflect.DeepEqual(got, want) {
		t.Errorf("options = %+v, want %+v", got, want)
	}
	if card.ID != first.ID {
		t.Errorf("id = %q, want %q", card.ID, first.ID)
	}

	// The watch ended with the entry found: a later write is no news.
	f.skipChatEvents(t)
	f.writeLog(t, `{"type":"system"}`)
	if f.chatEvent(t, 600*time.Millisecond) {
		t.Error("a chat update after the entry was found")
	}
}

func TestAskFallback_PreviewLogCreatedAfterTheCard(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	// Two directories above the log are missing when the watch starts, so it
	// has to follow them down.
	projects := filepath.Dir(filepath.Dir(transcript.PathIn(f.home, f.dir, f.conv)))
	if err := os.RemoveAll(projects); err != nil {
		t.Fatal(err)
	}
	f.block(t, layoutDialogTitle, layoutRows())
	f.waitDialog(t, layoutDialogTitle)
	wantLayoutCard(t, f.waitCard(t), 1)
	f.skipChatEvents(t)
	if _, err := os.Stat(projects); !os.IsNotExist(err) {
		t.Fatalf("%s is there already (%v), so this covers no missing log", projects, err)
	}

	f.writeLog(t, loggedLayout(t, "toolu_now", layoutQ.Question))
	if !f.chatEvent(t, 10*time.Second) {
		t.Fatal("no chat update after the log was created")
	}
	if got := f.waitCard(t).Questions[0].Options[2].Preview; got != layoutQ.Options[2].Preview {
		t.Errorf("preview = %q, want %q", got, layoutQ.Options[2].Preview)
	}
}

// Large: the card could take a preview from one of two log entries that differ; a matcher test misses the real log watch feeding a live card.
func TestAskFallback_PreviewLogDiffersSoNoneIsUsed(t *testing.T) {
	t.Parallel()
	f, _ := openLayoutCard(t, unusableLayoutLog(t)...)

	f.writeLog(t, loggedLayout(t, "toolu_a", layoutQ.Question, "A"), loggedLayout(t, "toolu_b", layoutQ.Question, "B"))
	if f.chatEvent(t, 600*time.Millisecond) {
		t.Error("a chat update for two entries that differ")
	}
	wantLayoutCard(t, f.waitCard(t), 1)
}

// Large: the log watch could outlive its block and update the chat on a later write; only a real block ending under a live watch shows it.
func TestAskFallback_PreviewLogWatchEndsWithTheBlock(t *testing.T) {
	t.Parallel()
	f, _ := openLayoutCard(t)
	// The same rows stay on screen, so only the end of the block ends the watch.
	f.block(t, "permission prompt", layoutRows())
	f.waitDialog(t, "permission prompt")
	f.skipChatEvents(t)

	f.writeLog(t, loggedLayout(t, "toolu_now", layoutQ.Question))
	if f.chatEvent(t, 600*time.Millisecond) {
		t.Error("a chat update from a log write after the block ended")
	}
}

// Large: a released preview question could list again as a screen card; only a real release with the dialog still on the holder shows it.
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

// Large: a picker or permission prompt could list a question card, so a tap types into it; a parser test misses the real status and screen the server joins.
func TestAskFallback_PickerAndPermissionPromptListNoCard(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		waitingFor string
		rows       []string
		why        string
	}{
		"picker":     {"dialog open", []string{"Select a thing", "❯ 1. One", "  2. Two", "Esc to cancel"}, "dialog"},
		"permission": {"permission prompt", agentfake.AskDialogRows("Which color?", "red", "blue"), "permission"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := startAskFixture(t, nil)
			f.block(t, tc.waitingFor, tc.rows)
			f.waitDialog(t, tc.waitingFor)
			testutil.WaitFor(t, 10*time.Second, "the failure to say "+tc.why, func() bool {
				failure := f.info(t).Failure
				return failure != nil && failure.Why == tc.why
			})
			f.noCardFor(t)
		})
	}
}

// Large: a dialog with no readable highlight could list a card whose answer picks the wrong row; a parser test misses the card list the server builds from a real screen.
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

// Large: a released dialog still open could list again when its screen text differs from the hook's; only a real holder screen shows it.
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
