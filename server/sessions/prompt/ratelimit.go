package prompt

import (
	"strings"
	"time"

	"github.com/elentok/gx/agentrunner/deliver"
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/prompttext"
)

// retryRateLimited replays one input in the existing Codex conversation. Hold
// the typing lock until Codex acknowledges the submit so that concurrent
// requests recheck the failed turn before any more input reaches the holder.
func retryRateLimited(p *Prompt, req wire.SessionPromptRequest, source string) (wire.SessionResult, error) {
	if req.Text != "" || req.Continue || req.Promote || len(req.Images) != 0 || len(req.Huh) != 0 {
		return sessions.Refusal(wire.ReasonSessionBadRequest, "Retry cannot include a new prompt"), nil
	}
	dir, _, res, err := p.sessions.SessionDir(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	release, err := lockTyping(p, req.ID, nil)
	if err != nil {
		return wire.SessionResult{}, err
	}
	defer release()
	meta, err := sessions.ReadMeta(dir)
	if err != nil {
		return wire.SessionResult{}, err
	}
	info := meta.Info()
	stale := sessions.Refusal(wire.ReasonStale, "the session changed; review its current state")
	if info.Status.State != wire.SessionRateLimited || req.RetryRateLimit != sessions.SessionStateToken(info) {
		return stale, nil
	}
	if !meta.IsDesign() || meta.Harness != string(harness.Codex) {
		return sessions.Refusal(wire.ReasonSessionNoAction, "this session has no Codex Design turn to retry"), nil
	}
	if source == promptSourceWeb {
		last, err := p.lastChatMessageID(req.ID, dir, meta)
		if err != nil {
			return wire.SessionResult{}, err
		}
		if last != req.LastMessage {
			return stale, nil
		}
	}
	path, ok := p.sessionChat.CodexRollout(meta.ChatMeta())
	if !ok {
		return sessions.Refusal(wire.ReasonSessionNoAction, "the failed prompt is unavailable"), nil
	}
	saved, err := codexsession.FailedPrompt(path)
	if err != nil {
		return wire.SessionResult{}, err
	}
	saved, _ = deliver.Strip(saved)
	text, refusal := prompttext.ValidatePromptText(saved, "the failed prompt")
	if refusal != nil {
		return *refusal, nil
	}
	if text == "" || strings.HasPrefix(text, "/") {
		return sessions.Refusal(wire.ReasonSessionNoAction, "the failed turn has no text prompt that Retry can send"), nil
	}

	run, closeRun, err := p.openActionRun(dir, RunOpts{})
	if err != nil {
		return wire.SessionResult{}, err
	}
	defer closeRun()
	target := newTarget(p, dir, run.Holder(), "rate-limit-retry", nil)
	target.Lock = nil // The request holds the lock through the acknowledgement.
	err = target.WithHeld(func() error {
		live, err := run.Holder().Watched()
		if err != nil {
			return err
		}
		if live == nil || live.Status.State != harness.RateLimited || live.ConversationID != meta.ConversationID {
			res = stale
			return nil
		}
		input, _, err := deliver.InputRead(run.Holder(), target.Typing)
		if err != nil {
			return err
		}
		if input != harness.InputEmpty {
			res = sessions.Refusal(wire.ReasonSessionNoAction, "Retry needs an empty Codex prompt")
			return nil
		}
		if err := run.CatchUp(); err != nil {
			return err
		}
		run.ClearPersonTyped()
		return target.Submit(text)
	})
	if err != nil || res.Refused {
		return res, err
	}
	started, err := waitRunStart(run, 3*time.Second)
	if err != nil {
		return wire.SessionResult{}, err
	}
	if !started {
		return sessions.Refusal(wire.ReasonSessionNoAction, "Codex has not confirmed the retry. Check the session before trying again."), nil
	}
	return wire.SessionResult{}, nil
}
