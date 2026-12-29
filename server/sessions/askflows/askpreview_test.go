package askflows_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
)

const (
	gridPreview = "+----+----+\n| a  | b  |\n+----+----+"
	chatReason  = `The user chose "Chat about this": they want to clarify these questions before answering. This is their reply, not an error, so do not mention a hook, a block or an error. Ask them what they want to discuss, then wait.`
)

// previewQuestions are two single-select questions, the first with previews.
func previewQuestions() []agentfake.AskQuestion {
	return []agentfake.AskQuestion{
		{Header: "Layout", Question: "Which layout?", Options: []agentfake.AskOption{
			{Label: "Grid", Description: "cells", Preview: gridPreview},
			{Label: "List", Description: "rows", Preview: "- a\n- b"},
		}},
		{Header: "Ship", Question: "Ship it?", Options: []agentfake.AskOption{{Label: "yes", Description: "now"}, {Label: "no", Description: "wait"}}},
	}
}

// askQuestions makes the fake ask questions through the hook.
func (f askFixture) askQuestions(t *testing.T, questions []agentfake.AskQuestion) (hookOut string) {
	t.Helper()
	hookOut = filepath.Join(t.TempDir(), "hook.out")
	call := &agentfake.AskCall{ToolUseID: "toolu_ask", OutFile: hookOut, Questions: questions}
	if err := agentfake.SendTUIControl(f.home, f.conv, agentfake.Control{Action: agentfake.ActionAskQuestion, Ask: call}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.esc() })
	f.waitBlocked(t)
	return hookOut
}

func decodeHook(t *testing.T, path string) hookOutput {
	t.Helper()
	var got hookOutput
	if err := json.Unmarshal([]byte(hookResult(t, path)), &got); err != nil {
		t.Fatal(err)
	}
	return got
}

// Large: Claude could get altered previews or lose the note; only the output of a real held hook process shows it.
func TestAskAnswer_ReturnsPreviewsUnchangedWithNotes(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	out := f.askQuestions(t, previewQuestions())
	if p := f.cards(t)[0].Questions[0].Options[0].Preview; p != gridPreview {
		t.Errorf("card preview = %q, want %q", p, gridPreview)
	}
	res := f.answer(t, wire.SessionAnswerRequest{Answers: []wire.SessionAnswer{{Choice: "1", Note: "wider"}, {Choice: "2"}}})
	if res.Refused {
		t.Fatalf("answer refused: %+v", res)
	}
	f.waitIdle(t)
	h := decodeHook(t, out).HookSpecificOutput
	want := []map[string]any{
		{"header": "Layout", "question": "Which layout?", "multiSelect": false, "options": []any{
			map[string]any{"label": "Grid", "description": "cells", "preview": gridPreview},
			map[string]any{"label": "List", "description": "rows", "preview": "- a\n- b"},
		}},
		{"header": "Ship", "question": "Ship it?", "multiSelect": false, "options": []any{
			map[string]any{"label": "yes", "description": "now"},
			map[string]any{"label": "no", "description": "wait"},
		}},
	}
	if !reflect.DeepEqual(h.UpdatedInput.Questions, want) {
		t.Errorf("questions = %v, want %v", h.UpdatedInput.Questions, want)
	}
	if !reflect.DeepEqual(h.UpdatedInput.Annotations, map[string]any{"Which layout?": map[string]any{"notes": "wider"}}) {
		t.Errorf("annotations = %v", h.UpdatedInput.Annotations)
	}
}

func TestAskAnswer_PreviewQuestionRefusesOtherAndTypedText(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	out := f.askQuestions(t, previewQuestions())
	for _, first := range []wire.SessionAnswer{{Choice: "other", Text: "mine"}, {Text: "mine"}} {
		res := f.answer(t, wire.SessionAnswerRequest{Answers: []wire.SessionAnswer{first, {Choice: "1"}}})
		if !res.Refused || res.Reason != wire.ReasonSessionBadRequest {
			t.Errorf("answer %+v = %+v, want %s", first, res, wire.ReasonSessionBadRequest)
		}
	}
	if b, _ := os.ReadFile(out); len(b) != 0 {
		t.Errorf("hook printed %q, want it still held", b)
	}
	if cards := f.cards(t); len(cards) != 1 {
		t.Errorf("cards = %+v, want the card kept", cards)
	}
}

func TestAskAnswer_ChatAboutDeniesWithTheNotes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		answers []wire.SessionAnswer
		want    string
	}{
		{"two notes and a pick", []wire.SessionAnswer{{Choice: "1", Note: " what on a phone? "}, {Note: "why now?"}},
			chatReason + "\nTheir note on \"Which layout?\": \"what on a phone?\"\nTheir note on \"Ship it?\": \"why now?\""},
		{"no note", nil, chatReason},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := startAskFixture(t, nil)
			out := f.askQuestions(t, previewQuestions())
			if res := f.answer(t, wire.SessionAnswerRequest{ChatAbout: true, Answers: tc.answers}); res.Refused {
				t.Fatalf("chat about this refused: %+v", res)
			}
			f.waitIdle(t)
			h := decodeHook(t, out).HookSpecificOutput
			if h.PermissionDecision != "deny" || h.PermissionDecisionReason != tc.want {
				t.Errorf("hook = %q %q, want deny %q", h.PermissionDecision, h.PermissionDecisionReason, tc.want)
			}
			if len(h.UpdatedInput.Answers) != 0 {
				t.Errorf("answers = %v, want none sent", h.UpdatedInput.Answers)
			}
			if cards := f.cards(t); len(cards) != 0 {
				t.Errorf("cards = %+v, want none after the answer", cards)
			}
		})
	}
}

func TestAskAnswer_ChatAboutOnAScreenCardSendsNoKey(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	d := f.openDialog(t, 0, colorQ)
	card := f.waitCardTitle(t, "Which color?")
	res := f.answer(t, wire.SessionAnswerRequest{CardID: card.ID, ChatAbout: true})
	if !res.Refused || res.Reason != wire.ReasonSessionBadRequest {
		t.Errorf("chat about this = %+v, want %s", res, wire.ReasonSessionBadRequest)
	}
	d.wantKeys(t)
}

func TestAskAnswer_ChatAboutNeedsPreviews(t *testing.T) {
	t.Parallel()
	f := startAskFixture(t, nil)
	// A multi-select question shows no preview, so its previews do not count.
	questions := previewQuestions()
	questions[0].MultiSelect = true
	out := f.askQuestions(t, questions)
	res := f.answer(t, wire.SessionAnswerRequest{ChatAbout: true, Answers: []wire.SessionAnswer{{Note: "why?"}}})
	if !res.Refused || res.Reason != wire.ReasonSessionBadRequest {
		t.Errorf("chat about this = %+v, want %s", res, wire.ReasonSessionBadRequest)
	}
	if b, _ := os.ReadFile(out); len(b) != 0 {
		t.Errorf("hook printed %q, want it still held", b)
	}
	if cards := f.cards(t); len(cards) != 1 {
		t.Errorf("cards = %+v, want the card kept", cards)
	}
}
