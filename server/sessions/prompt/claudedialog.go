package prompt

import (
	"cmp"
	"slices"
	"strings"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/prompt/dialogkeys"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

// dismissReason is what Claude reads when the person dismisses a held question.
const dismissReason = "The user doesn't want to proceed with this question. Do not ask again. STOP and wait for the user to tell you how to proceed."

var answerAt = dialogkeys.AnswerAt

// answerClaudeDialog resolves the held AskUserQuestion call of a claude-dialog
// card (already checked as the current one): Release hands it to the terminal
// dialog, ChatAbout or an answer with nothing picked denies it, and anything
// else must answer every question. A card with no held call is a fallback card,
// answered by keys; shown are its questions.
func (p *Prompt) answerClaudeDialog(req wire.SessionAnswerRequest, dir string, shown []wire.QuestionCardQuestion) wire.SessionResult {
	stale := sessions.Refusal(wire.ReasonStale, "the question moved on; review it first")
	var held *ops.AskHookRequest
	for _, h := range p.sessions.HeldAsks(req.ID) {
		if h.ToolUseID == req.CardID {
			held = &h
		}
	}
	if held == nil {
		res := dialogkeys.Answer(req, dir, dialogkeys.Config{
			Log:    p.log,
			Step:   cmp.Or(p.cfg.KeysSettleStep, DefaultKeysSettleStep),
			Cap:    cmp.Or(p.cfg.KeysSettleCap, DefaultKeysSettleCap),
			Settle: SettleScreen,
		})
		if req.ChatAbout && !res.Refused {
			var titles []string
			for _, q := range shown {
				titles = append(titles, q.Title)
			}
			if lines := dialogkeys.ChatNoteLines(titles, req.Answers); len(lines) > 0 {
				p.sessions.Watches.Start(func() { p.sendOnceIdle(dir, strings.Join(lines, "\n")) })
			}
		}
		return res
	}
	var res ops.AskHookResult
	switch {
	case req.Release:
		if !p.sessions.ReleaseAsk(req.ID, req.CardID) {
			return stale
		}
		return wire.SessionResult{}
	// Before the dismiss rule: a chat answer may carry only notes.
	case req.ChatAbout:
		if !dialogkeys.HasPreviews(*held) {
			return sessions.Refusal(wire.ReasonSessionBadRequest, dialogkeys.ChatAboutRefusal)
		}
		res = ops.AskHookResult{Decision: ops.AskHookDeny, Reason: dialogkeys.ChatReason(*held, req.Answers)}
	case !slices.ContainsFunc(req.Answers, dialogkeys.Answered):
		res = ops.AskHookResult{Decision: ops.AskHookDeny, Reason: dismissReason}
	default:
		input, refusal := dialogkeys.ClaudeUpdatedInput(*held, req.Answers)
		if refusal != "" {
			return sessions.Refusal(wire.ReasonSessionBadRequest, refusal)
		}
		res = ops.AskHookResult{Decision: ops.AskHookAllow, UpdatedInput: input}
	}
	if !p.sessions.ResolveAsk(req.ID, req.CardID, res) {
		return stale
	}
	return wire.SessionResult{}
}
