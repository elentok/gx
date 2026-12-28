package keyinput

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/agentrunner/codexui"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/sessions/prompt/dialogkeys"
	"github.com/elentok/gx/server/wire"
)

const codexQuestionPoll = 20 * time.Millisecond

// CodexQuestionText is the text the Codex screen draws for q: the raw
// question, or the title for a card that carries none.
func CodexQuestionText(q wire.QuestionCardQuestion) string {
	return cmp.Or(q.Question, q.Title)
}

// CheckOverlay waits for the overlay's header to read question i+1 (a late
// redraw is not a mismatch), then compares the rest of the screen with the
// card's question. It returns a description of the difference, or "".
func CheckOverlay(c *holder.HolderClient, wait time.Duration, i, total int, q wire.QuestionCardQuestion) string {
	want := i + 1
	deadline := time.Now().Add(wait)
	var o codexui.Overlay
	for {
		rows, _, err := c.Screen(0)
		ok := false
		if err == nil {
			o, ok = codexui.ParseOverlay(rows)
		}
		if ok && o.Number == want {
			break
		}
		if time.Now().After(deadline) {
			if !ok {
				return "the screen is not a question layout gx can read"
			}
			return fmt.Sprintf("the screen shows question %d, not %d", o.Number, want)
		}
		time.Sleep(codexQuestionPoll)
	}
	numbered := NumberedOptions(q)
	switch {
	case o.Total != total:
		return fmt.Sprintf("the screen has %d questions, the card has %d", o.Total, total)
	case claudeui.Normalize(o.Question) != claudeui.Normalize(CodexQuestionText(q)):
		return "the question text on the screen differs from the card"
	case o.Rows != len(numbered)+1:
		return fmt.Sprintf("the screen has %d rows, the card has %d options", o.Rows-1, len(numbered))
	case o.Cursor != 1 || o.NotesOpen:
		return "the screen's cursor is not on the first row"
	// "submit all" ends only a call with several questions.
	case o.LastQuestion != (total > 1 && i == total-1):
		return "the screen's footer does not match the question's position"
	}
	for j, opt := range numbered {
		if claudeui.Normalize(o.Labels[j]) != claudeui.Normalize(opt.Label) {
			return fmt.Sprintf("row %d on the screen differs from the card", j+1)
		}
	}
	return ""
}

// NumberedOptions is the options Codex's overlay numbers: the card's rows
// without its free-text row, which is the overlay's own None of the above.
func NumberedOptions(q wire.QuestionCardQuestion) []wire.QuestionCardOption {
	return slices.DeleteFunc(slices.Clone(q.Options), func(o wire.QuestionCardOption) bool { return o.Text })
}

// CodexQuestionKeys is the keys of every question, in order. An option k is
// digit k; a note on it is Down x (k-1), Tab, the text, Enter; free text on
// None of the above is Down to the last row, Enter, the text, Enter.
func CodexQuestionKeys(card wire.QuestionCard, answers []wire.SessionAnswer) ([][]KeyInput, *wire.SessionResult) {
	bad := func(msg string) ([][]KeyInput, *wire.SessionResult) {
		res := sessions.Refusal(wire.ReasonSessionBadRequest, msg)
		return nil, &res
	}
	key := func(k string) wire.SessionKeysRequest { return wire.SessionKeysRequest{Key: k, OnlyBlocked: true} }
	typed := func(s string) wire.SessionKeysRequest { return wire.SessionKeysRequest{Text: s, OnlyBlocked: true} }
	downs := func(n int) (out []wire.SessionKeysRequest) {
		for range n {
			out = append(out, key("down"))
		}
		return out
	}
	var plan [][]KeyInput
	for i, q := range card.Questions {
		a := dialogkeys.AnswerAt(answers, i)
		note, text := strings.TrimSpace(a.Note), strings.TrimSpace(a.Text)
		numbered := NumberedOptions(q)
		var ks []wire.SessionKeysRequest
		freeText := a.Choice == chat.CodexFreeTextID && len(numbered) < len(q.Options)
		switch {
		case a.Choice != "" && !freeText:
			k, err := strconv.Atoi(a.Choice)
			if err != nil || k < 1 || k > len(numbered) || k > 9 {
				return bad(fmt.Sprintf("choice %q is not an option of question %d", a.Choice, i+1))
			}
			if note == "" {
				ks = []wire.SessionKeysRequest{key(a.Choice)}
				break
			}
			ks = append(downs(k-1), key("tab"), typed(note), key("enter"))
		case text != "":
			ks = append(downs(len(numbered)), key("enter"), typed(text), key("enter"))
		default:
			return bad(fmt.Sprintf("question %d needs an answer", i+1))
		}
		checked := make([]KeyInput, len(ks))
		for j, k := range ks {
			in, res := ValidateSessionKeys(k)
			if res.Refused {
				return nil, &res
			}
			checked[j] = in
		}
		plan = append(plan, checked)
	}
	if len(plan) == 0 {
		return bad("the card has no questions")
	}
	return plan, nil
}
