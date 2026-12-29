package askflows_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/sessions/prompt"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
)

func askOpts(labels ...string) []agentfake.AskOption {
	var out []agentfake.AskOption
	for _, l := range labels {
		out = append(out, agentfake.AskOption{Label: l, Description: "about " + l})
	}
	return out
}

var (
	colorQ = agentfake.AskQuestion{Header: "Color", Question: "Which color?", Options: askOpts("red", "blue")}
	sizesQ = agentfake.AskQuestion{Header: "Sizes", Question: "Which sizes?", MultiSelect: true, Options: askOpts("S", "M", "L")}
	nameQ  = agentfake.AskQuestion{Header: "Name", Question: "Which name?", Options: askOpts("Ann", "Bob")}
)

// keyDialog is an interactive dialog the fake shows with no hook; the keys it
// reads and the answers it ends with land in files.
type keyDialog struct {
	keys, answers string
}

func (f askFixture) openDialog(t *testing.T, mutateAfter int, qs ...agentfake.AskQuestion) keyDialog {
	t.Helper()
	return f.openScreen(t, agentfake.AskScreen{Questions: qs, MutateAfterKeys: mutateAfter})
}

// openScreen is openDialog for a screen with other settings.
func (f askFixture) openScreen(t *testing.T, screen agentfake.AskScreen) keyDialog {
	t.Helper()
	dir := t.TempDir()
	d := keyDialog{keys: filepath.Join(dir, "keys"), answers: filepath.Join(dir, "answers")}
	screen.KeysFile, screen.AnswersFile = d.keys, d.answers
	if err := agentfake.SendTUIControl(f.home, f.conv, agentfake.Control{Action: agentfake.ActionAskScreen, AskScreen: &screen}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.esc() })
	return d
}

// recorded is the keys the fake read, one per line.
func (d keyDialog) recorded() []string {
	b, err := os.ReadFile(d.keys)
	if err != nil || len(b) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

// ended waits for the dialog to end and returns what it ended with.
func (d keyDialog) ended(t *testing.T) string {
	t.Helper()
	var out string
	servertest.WaitFor(t, 10*time.Second, "the dialog to end", func() bool {
		b, err := os.ReadFile(d.answers)
		out = string(b)
		return err == nil && len(b) > 0
	})
	return out
}

func (d keyDialog) endedWith(t *testing.T, want map[string]string) {
	t.Helper()
	var got map[string]string
	if err := json.Unmarshal([]byte(d.ended(t)), &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("answers = %v (%v), want %v", got, err, want)
	}
}

func (d keyDialog) wantKeys(t *testing.T, want ...string) {
	t.Helper()
	if got := d.recorded(); !reflect.DeepEqual(got, want) {
		t.Errorf("keys = %v, want %v", got, want)
	}
}

func chars(s string) []string { return strings.Split(s, "") }

// waitCardTitle polls until the card is for the question title.
func (f askFixture) waitCardTitle(t *testing.T, title string) wire.QuestionCard {
	t.Helper()
	var card wire.QuestionCard
	servertest.WaitFor(t, 10*time.Second, "the card of "+title, func() bool {
		for _, c := range f.cards(t) {
			if len(c.Questions) == 1 && c.Questions[0].Title == title {
				card = c
				return true
			}
		}
		return false
	})
	return card
}

func (f askFixture) answerCard(t *testing.T, card wire.QuestionCard, a wire.SessionAnswer) wire.SessionResult {
	t.Helper()
	return f.answer(t, wire.SessionAnswerRequest{CardID: card.ID, Answers: []wire.SessionAnswer{a}})
}

func TestAskKeys_SingleSelectMovesDownThenEnter(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	d := f.openDialog(t, 0, colorQ)
	card := f.waitCardTitle(t, "Which color?")
	if res := f.answerCard(t, card, wire.SessionAnswer{Choice: "2"}); res.Refused {
		t.Fatalf("refused: %+v", res)
	}
	d.endedWith(t, map[string]string{"Which color?": "blue"})
	d.wantKeys(t, "down", "enter")
}

func TestAskKeys_SingleSelectOtherTypesIntoTheLastRow(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	d := f.openDialog(t, 0, colorQ)
	card := f.waitCardTitle(t, "Which color?")
	if res := f.answerCard(t, card, wire.SessionAnswer{Choice: "other", Text: "teal"}); res.Refused {
		t.Fatalf("refused: %+v", res)
	}
	d.endedWith(t, map[string]string{"Which color?": "teal"})
	d.wantKeys(t, append(append([]string{"down", "down"}, chars("teal")...), "enter")...)
}

func TestAskKeys_MultiSelectTogglesThenAdvancesOnTheNextRow(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	d := f.openDialog(t, 0, sizesQ)
	card := f.waitCardTitle(t, "Which sizes?")
	if res := f.answerCard(t, card, wire.SessionAnswer{Choices: []string{"1", "3"}}); res.Refused {
		t.Fatalf("refused: %+v", res)
	}
	d.endedWith(t, map[string]string{"Which sizes?": "S, L"})
	d.wantKeys(t, "enter", "down", "down", "enter", "down", "down", "enter")
}

func TestAskKeys_MultiSelectOtherIsTypedNeverEntered(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	d := f.openDialog(t, 0, sizesQ)
	card := f.waitCardTitle(t, "Which sizes?")
	if res := f.answerCard(t, card, wire.SessionAnswer{Choices: []string{"2", "other"}, Text: "XL"}); res.Refused {
		t.Fatalf("refused: %+v", res)
	}
	d.endedWith(t, map[string]string{"Which sizes?": "M, XL"})
	// Enter on the typed row would uncheck it: after the text, Down to Next.
	d.wantKeys(t, "down", "enter", "down", "down", "X", "L", "down", "enter")
}

// Large: an answer could land on the wrong question or leave the review unsubmitted; only a real holder redrawing between cards shows it.
func TestAskKeys_ThreeQuestionsAnswerOneCardEachAndSubmitTheReview(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	d := f.openDialog(t, 0, colorQ, sizesQ, nameQ)
	if res := f.answerCard(t, f.waitCardTitle(t, "Which color?"), wire.SessionAnswer{Choice: "1"}); res.Refused {
		t.Fatalf("q1 refused: %+v", res)
	}
	if res := f.answerCard(t, f.waitCardTitle(t, "Which sizes?"), wire.SessionAnswer{Choices: []string{"2"}}); res.Refused {
		t.Fatalf("q2 refused: %+v", res)
	}
	if res := f.answerCard(t, f.waitCardTitle(t, "Which name?"), wire.SessionAnswer{Choice: "other", Text: "Cy"}); res.Refused {
		t.Fatalf("q3 refused: %+v", res)
	}
	d.endedWith(t, map[string]string{"Which color?": "red", "Which sizes?": "M", "Which name?": "Cy"})
	want := []string{"enter", "down", "enter", "down", "down", "down", "enter", "down", "down", "C", "y", "enter", "enter"}
	d.wantKeys(t, want...)
}

func TestAskKeys_TwoQuestionDialogSubmitsEitherReviewScreen(t *testing.T) {
	t.Parallel()
	for name, layout := range map[string]string{"new": "", "old": agentfake.ReviewLayoutOld} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := startAskFixture(t, nil)
			d := f.openScreen(t, agentfake.AskScreen{Questions: []agentfake.AskQuestion{colorQ, nameQ}, ReviewLayout: layout})
			for _, title := range []string{"Which color?", "Which name?"} {
				if res := f.answerCard(t, f.waitCardTitle(t, title), wire.SessionAnswer{Choice: "1"}); res.Refused {
					t.Fatalf("%s refused: %+v", title, res)
				}
			}
			d.endedWith(t, map[string]string{"Which color?": "red", "Which name?": "Ann"})
			d.wantKeys(t, "enter", "enter", "enter")
		})
	}
}

// Large: gx could keep pressing Enter on a review screen it cannot read; only a real holder records the keys sent.
func TestAskKeys_UnreadableReviewScreenIsRefusedWithNoMoreKeys(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	d := f.openScreen(t, agentfake.AskScreen{Questions: []agentfake.AskQuestion{colorQ, nameQ}, ReviewLayout: agentfake.ReviewLayoutUnreadable})
	if res := f.answerCard(t, f.waitCardTitle(t, "Which color?"), wire.SessionAnswer{Choice: "1"}); res.Refused {
		t.Fatalf("q1 refused: %+v", res)
	}
	res := f.answerCard(t, f.waitCardTitle(t, "Which name?"), wire.SessionAnswer{Choice: "1"})
	if !res.Refused || res.Reason != wire.ReasonNotAnswerable || !strings.HasPrefix(res.Message, "Stopped, the dialog is still open: ") {
		t.Fatalf("result = %+v, want a not-answerable refusal", res)
	}
	d.wantKeys(t, "enter", "enter")
	if _, err := os.Stat(d.answers); err == nil {
		t.Error("the dialog ended")
	}
}

// Large: a side panel could hide the card or send the answer to the wrong row; only a real holder screen and keys show it.
func TestAskKeys_BesidePanelCardsListAndAnswersReachTheDialog(t *testing.T) {
	t.Parallel()
	type step struct {
		title, kind string
		answer      wire.SessionAnswer
	}
	color := step{"Which color?", "options", wire.SessionAnswer{Choice: "2"}}
	sizes := step{"Which sizes?", "multi-select", wire.SessionAnswer{Choices: []string{"1", "3"}}}
	name := step{"Which name?", "options", wire.SessionAnswer{Choice: "1"}}
	for caseName, tc := range map[string]struct {
		questions []agentfake.AskQuestion
		steps     []step
		want      map[string]string
	}{
		"single-select": {[]agentfake.AskQuestion{colorQ}, []step{color}, map[string]string{"Which color?": "blue"}},
		"multi-select":  {[]agentfake.AskQuestion{sizesQ}, []step{sizes}, map[string]string{"Which sizes?": "S, L"}},
		"several questions": {
			[]agentfake.AskQuestion{colorQ, sizesQ, nameQ},
			[]step{color, sizes, name},
			map[string]string{"Which color?": "blue", "Which sizes?": "S, L", "Which name?": "Ann"},
		},
	} {
		t.Run(caseName, func(t *testing.T) {
			t.Parallel()
			f := startAskFixture(t, nil)
			d := f.openScreen(t, agentfake.AskScreen{Questions: tc.questions, Panel: true})
			for _, s := range tc.steps {
				card := f.waitCardTitle(t, s.title)
				if q := card.Questions[0]; q.Kind != s.kind || len(q.Options) < 3 {
					t.Fatalf("card question = %+v, want kind %q with its options", q, s.kind)
				}
				if res := f.answerCard(t, card, s.answer); res.Refused {
					t.Fatalf("%s refused: %+v", s.title, res)
				}
			}
			d.endedWith(t, tc.want)
		})
	}
}

// Large: keys could keep going after the screen changed and pick a wrong answer; only a real holder redrawing mid-answer shows it.
func TestAskKeys_ScreenChangingBetweenKeysStopsWithAnErrorAndLeavesTheDialogOpen(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	d := f.openDialog(t, 1, colorQ)
	card := f.waitCardTitle(t, "Which color?")
	res := f.answerCard(t, card, wire.SessionAnswer{Choice: "2"})
	if !res.Refused || res.Reason != wire.ReasonNotAnswerable || !strings.Contains(res.Message, "dialog is still open") {
		t.Fatalf("result = %+v, want a not-answerable refusal", res)
	}
	d.wantKeys(t, "down")
	if _, err := os.Stat(d.answers); err == nil {
		t.Error("the dialog ended")
	}
	if st := f.info(t).Status; st.State != wire.SessionBlocked {
		t.Errorf("status = %+v, want blocked: the dialog is open", st)
	}
}

func TestAskKeys_StaleCardIdSendsNothing(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	d := f.openDialog(t, 0, colorQ)
	card := f.waitCardTitle(t, "Which color?")
	for _, id := range []string{"x" + card.ID, strings.Replace(card.ID, "-", "-9", 1), card.ID[:len(card.ID)-1] + "0"} {
		res := f.answer(t, wire.SessionAnswerRequest{CardID: id, Answers: []wire.SessionAnswer{{Choice: "2"}}})
		if !res.Refused || res.Reason != wire.ReasonStale {
			t.Errorf("id %q: result = %+v, want stale", id, res)
		}
	}
	d.wantKeys(t)
}

func TestAskKeys_DismissSendsEsc(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	d := f.openDialog(t, 0, colorQ)
	card := f.waitCardTitle(t, "Which color?")
	if res := f.answerCard(t, card, wire.SessionAnswer{}); res.Refused {
		t.Fatalf("refused: %+v", res)
	}
	if got := d.ended(t); got != `"cancelled"` {
		t.Errorf("ended = %s, want cancelled", got)
	}
	d.wantKeys(t, "esc")
}

// Large: a note's newline could submit it early, or its Esc and Enter go missing; only a real holder records the exact keys.
func TestAskKeys_PreviewAnswerTypesTheNoteOnOneLineThenEnters(t *testing.T) {
	t.Parallel()
	// Long enough to wrap on screen. The panel also wraps the open field's footer.
	const note = "keep 2 columns, and make the left one narrow enough for phones"
	for name, panel := range map[string]bool{"plain": false, "beside the panel": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// The production settle step: the fake's large panel frames arrive in
			// parts, and the fixture's short step can read one half drawn.
			f := startAskFixture(t, nil, func(c *server.Config) { c.KeysSettleStep = prompt.DefaultKeysSettleStep })
			d := f.openScreen(t, agentfake.AskScreen{Questions: []agentfake.AskQuestion{layoutQ}, Panel: panel})
			card := f.waitCardTitle(t, layoutQ.Question)
			typed := " " + strings.Replace(note, ", ", ",\r\n", 1) + "\n"
			if res := f.answerCard(t, card, wire.SessionAnswer{Choice: "2", Note: typed}); res.Refused {
				t.Fatalf("refused: %+v", res)
			}
			d.endedWith(t, map[string]string{layoutQ.Question: "Stacked", "note: " + layoutQ.Question: note})
			d.wantKeys(t, append(append([]string{"down", "n"}, chars(note)...), "esc", "enter")...)
		})
	}
}

// Large: the key sender could act on a half-drawn frame and stop or pick wrong; only a real holder drawing in two parts, on a real clock, shows it.
func TestAskKeys_AFrameDrawnInTwoPartsIsAnswered(t *testing.T) {
	t.Parallel()
	// Longer than the fixture's 20ms settle step, shorter than the 1500ms cap.
	const pause = 150 * time.Millisecond
	t.Run("preview note", func(t *testing.T) {
		t.Parallel()
		f := startAskFixture(t, nil)
		d := f.openScreen(t, agentfake.AskScreen{Questions: []agentfake.AskQuestion{layoutQ}, Panel: true, FramePause: int64(pause)})
		card := f.waitCardTitle(t, layoutQ.Question)
		if res := f.answerCard(t, card, wire.SessionAnswer{Choice: "2", Note: "narrow"}); res.Refused {
			t.Fatalf("refused: %+v", res)
		}
		d.endedWith(t, map[string]string{layoutQ.Question: "Stacked", "note: " + layoutQ.Question: "narrow"})
		d.wantKeys(t, append(append([]string{"down", "n"}, chars("narrow")...), "esc", "enter")...)
	})
	t.Run("review screen", func(t *testing.T) {
		t.Parallel()
		f := startAskFixture(t, nil)
		d := f.openScreen(t, agentfake.AskScreen{Questions: []agentfake.AskQuestion{colorQ, nameQ}, Panel: true, FramePause: int64(pause)})
		for _, title := range []string{"Which color?", "Which name?"} {
			if res := f.answerCard(t, f.waitCardTitle(t, title), wire.SessionAnswer{Choice: "1"}); res.Refused {
				t.Fatalf("%s refused: %+v", title, res)
			}
		}
		d.wantKeys(t, "enter", "enter", "enter")
	})
}

// Large: note text could be typed into a screen that changed after `n`; only a real holder redrawing and recording keys shows it.
func TestAskKeys_PreviewScreenChangingDuringTheNoteStopsTheKeys(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	d := f.openDialog(t, 2, layoutQ)
	card := f.waitCardTitle(t, layoutQ.Question)
	res := f.answerCard(t, card, wire.SessionAnswer{Choice: "2", Note: "hi"})
	if !res.Refused || res.Reason != wire.ReasonNotAnswerable || !strings.Contains(res.Message, "dialog is still open") {
		t.Fatalf("result = %+v, want a not-answerable refusal", res)
	}
	d.wantKeys(t, "down", "n")
	if _, err := os.Stat(d.answers); err == nil {
		t.Error("the dialog ended")
	}
}

func TestAskKeys_PreviewNoteAlreadyOnScreenIsNotTypedOver(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	rows := layoutRows()
	for i := range rows {
		rows[i] = strings.Replace(rows[i], "press n to add notes", "typed at the terminal", 1)
	}
	d := f.openScreen(t, agentfake.AskScreen{Questions: []agentfake.AskQuestion{layoutQ}, Rows: rows})
	card := f.waitCardTitle(t, layoutQ.Question)
	res := f.answerCard(t, card, wire.SessionAnswer{Choice: "1", Note: "mine"})
	if !res.Refused || res.Reason != wire.ReasonNotAnswerable {
		t.Fatalf("result = %+v, want a not-answerable refusal", res)
	}
	d.wantKeys(t)
}

func TestAskKeys_PreviewTakesNoFreeTextAndItsLastOption(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	d := f.openDialog(t, 0, layoutQ)
	card := f.waitCardTitle(t, layoutQ.Question)
	for name, a := range map[string]wire.SessionAnswer{
		"text":                {Text: "teal"},
		"other":               {Choice: "other", Text: "teal"},
		"other with no text":  {Choice: "other"},
		"pick with text":      {Choice: "1", Text: "teal"},
		"two picks":           {Choices: []string{"1", "2"}},
		"no such option":      {Choice: "4"},
		"note with no pick":   {Note: "only a note"},
		"note with a tab":     {Choice: "1", Note: "a\tb"},
		"note with an escape": {Choice: "1", Note: "a\x1bb"},
	} {
		if res := f.answerCard(t, card, a); !res.Refused || res.Reason != wire.ReasonBadChoice {
			t.Errorf("%s = %+v, want a bad-choice refusal", name, res)
		}
	}
	d.wantKeys(t)
	if res := f.answerCard(t, card, wire.SessionAnswer{Choice: "3"}); res.Refused {
		t.Fatalf("refused: %+v", res)
	}
	d.endedWith(t, map[string]string{layoutQ.Question: "Grid"})
	d.wantKeys(t, "down", "down", "enter")
}

func TestAskKeys_PreviewDismissSendsEsc(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	d := f.openDialog(t, 0, layoutQ)
	card := f.waitCardTitle(t, layoutQ.Question)
	if res := f.answerCard(t, card, wire.SessionAnswer{}); res.Refused {
		t.Fatalf("refused: %+v", res)
	}
	if got := d.ended(t); got != `"cancelled"` {
		t.Errorf("ended = %s, want cancelled", got)
	}
	d.wantKeys(t, "esc")
}

// chatAbout answers the preview card of layoutQ with "Chat about this" and
// waits for the chat row to end the dialog and clear the card.
func (f askFixture) chatAbout(t *testing.T, d keyDialog, card wire.QuestionCard, a wire.SessionAnswer) {
	t.Helper()
	res := f.answer(t, wire.SessionAnswerRequest{CardID: card.ID, ChatAbout: true, Answers: []wire.SessionAnswer{a}})
	if res.Refused {
		t.Fatalf("refused: %+v", res)
	}
	if got := d.ended(t); got != `"chat"` {
		t.Errorf("ended = %s, want chat", got)
	}
	d.wantKeys(t, "down", "down", "down", "enter")
	servertest.WaitFor(t, 10*time.Second, "the card to clear", func() bool { return len(f.cards(t)) == 0 })
}

// input is every byte the fake claude has read.
func (f askFixture) input() string {
	b, _ := os.ReadFile(agentfake.TUIInputPath(f.home, f.conv))
	return string(b)
}

// moreInput says whether the fake reads more than before within the window.
func (f askFixture) moreInput(before string) bool {
	return servertest.Poll(time.Second, func() bool { return f.input() != before })
}

// Large: the note could be typed while Claude is still busy and get lost; only a real session status and pty show when it is sent.
func TestAskKeys_PreviewChatAboutSendsTheNoteOnceClaudeIsIdle(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	d := f.openScreen(t, agentfake.AskScreen{Questions: []agentfake.AskQuestion{layoutQ}, BusyAfterChat: true})
	card := f.waitCardTitle(t, layoutQ.Question)
	f.chatAbout(t, d, card, wire.SessionAnswer{Choice: "2", Note: " why\nstacked? "})
	busy := f.input()
	if f.moreInput(busy) || strings.Contains(busy, "Their note") {
		t.Fatalf("typed while claude was busy: %q", f.input())
	}
	if err := agentfake.SendTUIControl(f.home, f.conv, agentfake.Control{Action: agentfake.ActionFinish}); err != nil {
		t.Fatal(err)
	}
	const typed = `Their note on "Which layout?": "why stacked?"` + "\r"
	servertest.WaitFor(t, 10*time.Second, "the note prompt", func() bool { return strings.HasSuffix(f.input(), "\r") && f.input() != busy })
	// The note starts a turn the fake holds until told to finish.
	servertest.WaitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
	if err := agentfake.SendTUIControl(f.home, f.conv, agentfake.Control{Action: agentfake.ActionFinish}); err != nil {
		t.Fatal(err)
	}
	f.waitIdle(t)
	if got := strings.TrimPrefix(f.input(), busy); got != typed {
		t.Errorf("typed once idle = %q, want %q", got, typed)
	}
}

// Large: a blank note could still send Claude a prompt; only the bytes the fake agent reads from a real pty show it.
func TestAskKeys_PreviewChatAboutWithoutANoteSendsNoPrompt(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	d := f.openDialog(t, 0, layoutQ)
	card := f.waitCardTitle(t, layoutQ.Question)
	f.chatAbout(t, d, card, wire.SessionAnswer{Choice: "2", Note: " \n "})
	// The chat row's Enter is the last thing claude reads.
	const keys = "\x1b[B\x1b[B\x1b[B\r"
	if f.moreInput(keys) {
		t.Errorf("input = %q, want only the keys %q", f.input(), keys)
	}
}

// Large: a note Claude never takes could vanish with no delivery card; only the real prompt path against swallowed Enters shows it.
func TestAskKeys_PreviewChatAboutFailedNoteSendRaisesTheDeliveryCard(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil, func(c *server.Config) { c.PromptGrace = rigs.FirstPromptGrace })
	d := f.openDialog(t, 0, layoutQ)
	card := f.waitCardTitle(t, layoutQ.Question)
	// The dialog's own Enter is not swallowed; the note prompt's are.
	for range 10 {
		if err := agentfake.SendTUIControl(f.home, f.conv, agentfake.Control{Action: agentfake.ActionSwallowEnter}); err != nil {
			t.Fatal(err)
		}
	}
	f.chatAbout(t, d, card, wire.SessionAnswer{Note: "why?"})
	got := servertest.WaitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool {
		return s.Actionable.Kind == wire.DeliverySendFailed
	}).Actionable
	if want := `Their note on "Which layout?": "why?"`; got.CopyText != want {
		t.Errorf("card text = %q, want %q", got.CopyText, want)
	}
}

func TestAskKeys_PreviewChatAboutRefusesAControlCharacterBeforeAnyKey(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	d := f.openDialog(t, 0, layoutQ)
	card := f.waitCardTitle(t, layoutQ.Question)
	res := f.answer(t, wire.SessionAnswerRequest{CardID: card.ID, ChatAbout: true, Answers: []wire.SessionAnswer{{Note: "a\x1bb"}}})
	if !res.Refused || res.Reason != wire.ReasonBadChoice {
		t.Errorf("result = %+v, want a bad-choice refusal", res)
	}
	d.wantKeys(t)
}

// keys sends named keys through the keys route.
func (f askFixture) keys(t *testing.T, names ...string) {
	t.Helper()
	for _, n := range names {
		res, err := f.h.Client.Sessions.Keys(f.ctx, wire.SessionKeysRequest{ID: f.id, Key: n})
		if err != nil || res.Refused {
			t.Fatalf("key %q = %+v, %v", n, res, err)
		}
	}
}

func TestAskKeys_DigitsActPerScreenKind(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	// Single-select: a digit picks and advances at once.
	d := f.openDialog(t, 0, colorQ)
	f.waitCardTitle(t, "Which color?")
	f.keys(t, "2")
	d.endedWith(t, map[string]string{"Which color?": "blue"})

	// Multi-select: a digit toggles and the cursor stays; Next advances.
	f.waitIdle(t)
	d = f.openDialog(t, 0, sizesQ)
	f.waitCardTitle(t, "Which sizes?")
	f.keys(t, "1", "3", "down", "down", "down", "down", "enter")
	d.endedWith(t, map[string]string{"Which sizes?": "S, L"})
}

func TestAskKeys_ReviewScreenShowsACardAndSubmitsOnAnswer(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	d := f.openDialog(t, 0, colorQ, nameQ)
	f.waitCardTitle(t, "Which color?")
	// Answered at the terminal, so gx's own submit never runs.
	f.keys(t, "1", "2")
	card := f.waitCardTitle(t, "Ready to submit your answers?")
	q := card.Questions[0]
	if len(q.Options) != 2 || q.Options[0].Label != "Submit answers" || q.Options[1].Label != "Cancel" || !strings.Contains(q.Body, "red") {
		t.Fatalf("review card = %+v", q)
	}
	if res := f.answerCard(t, card, wire.SessionAnswer{Choice: "1"}); res.Refused {
		t.Fatalf("refused: %+v", res)
	}
	d.endedWith(t, map[string]string{"Which color?": "red", "Which name?": "Bob"})
}
