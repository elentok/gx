package prompt

import (
	"cmp"
	"fmt"
	"time"

	"github.com/elentok/gx/agentrunner/codexui"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/prompt/keyinput"
	"github.com/elentok/gx/server/wire"
)

// DefaultCodexQuestionWait bounds the wait for the overlay to show the next
// question's header.
const DefaultCodexQuestionWait = 2 * time.Second

// codexAsker holds the Codex question methods, keeping Prompt's own method count down.
type codexAsker struct{ *Prompt }

// answerCodexQuestion types the answers into Codex's question overlay, one
// question at a time. Before each question it reads the screen and checks it
// against the card; on any difference it stops, so gx never sends keys to a
// screen it did not verify. The cursor starts on row 1 on every question, so
// the moves do not depend on where it was.
func (p codexAsker) answerCodexQuestion(req wire.SessionAnswerRequest, card wire.QuestionCard, source string) (wire.SessionResult, error) {
	plan, refusal := keyinput.CodexQuestionKeys(card, req.Answers)
	if refusal != nil {
		return *refusal, nil
	}
	dir, res, err := p.codexQuestionReady(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	c, err := holder.DialHolder(dir)
	if err != nil {
		return sessions.Refusal(wire.ReasonSessionNotLive, fmt.Sprintf("session %s has no live holder", req.ID)), nil
	}
	if rows, _, err := c.Screen(0); err != nil {
		return sessions.Refusal(wire.ReasonCodexNotReady, "the question is not on the screen yet; try again"), nil
	} else if _, ok := codexui.ParseOverlay(rows); !ok {
		return sessions.Refusal(wire.ReasonCodexNotReady, "the question is not on the screen yet; try again"), nil
	}
	wait := cmp.Or(p.cfg.CodexQuestionWait, DefaultCodexQuestionWait)
	sentAny := false
	stop := func(msg string) (wire.SessionResult, error) {
		if sentAny {
			return sessions.Refusal(wire.ReasonCodexStopped, msg+"; finish this question in Screen"), nil
		}
		return sessions.Refusal(wire.ReasonCodexMismatch, msg+"; nothing was sent"), nil
	}
	for i, q := range card.Questions {
		if msg := keyinput.CheckOverlay(c, wait, i, len(card.Questions), q); msg != "" {
			return stop(msg)
		}
		for j, k := range plan[i] {
			k.ID = req.ID
			if i == len(plan)-1 && j == len(plan[i])-1 {
				// The last key submits; it waits for the session to leave Blocked.
				res, err := keysSender{p.Prompt}.keysSession(k.SessionKeysRequest, source)
				if res.Refused && sentAny {
					return stop(res.Message)
				}
				return res, err
			}
			sent, err := keysSender{p.Prompt}.sendSessionKeys(k, source)
			if err != nil {
				return wire.SessionResult{}, err
			}
			if sent.res.Refused {
				return stop(sent.res.Message)
			}
			sentAny = true
		}
	}
	return wire.SessionResult{}, nil
}

// codexQuestionReady refuses unless the session is Blocked on a question.
func (p codexAsker) codexQuestionReady(id string) (string, wire.SessionResult, error) {
	p.sessions.Watches.MetaMu.Lock()
	defer p.sessions.Watches.MetaMu.Unlock()
	dir, meta, res, err := p.sessions.SessionDir(id)
	if res.Refused || err != nil {
		return dir, res, err
	}
	if st := meta.Info().Status; st.State != wire.SessionBlocked || st.Kind != "question" {
		return dir, sessions.Refusal(wire.ReasonCodexNotReady, fmt.Sprintf("session %s is not blocked on a question yet; try again", id)), nil
	}
	return dir, wire.SessionResult{}, nil
}
