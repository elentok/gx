package holder

import (
	"errors"
	"fmt"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/agentrunner/codexui"
	"github.com/elentok/gx/harness"
)

// ErrNotApprovable is an Allow on a Codex dialog gx cannot read: Esc still
// cancels it, but nothing says which option approves.
var ErrNotApprovable = errors.New("dialog is not approvable")

// PermissionPrompt is the waitingFor of both tool permission and plan
// approval. Their first option is "Yes", so Enter allows.
const PermissionPrompt = "permission prompt"

// HolderAnswerer answers an agent's permission dialog over a holder. The queue
// (Pty.Answer) and the keys route share it, so both need only a holder, the
// agent dir and the timing parameters.
type HolderAnswerer struct {
	Holder *HolderClient
	// Dir is the agent dir the Codex hook writes its request and decision in.
	Dir  string
	Poll time.Duration
	// Grace is how long an answer waits for the agent to move on.
	Grace time.Duration
	// gate decides on a Codex screen gx cannot read when there is no hook
	// request. Nil refuses both decisions with ErrRequestMismatch.
	gate func(decision agentrunner.Decision, approvable bool) error

	// Died maps a failed holder call; nil keeps the error.
	Died func(error) error
	// MarkDied records a session that is lost mid deny-reason; nil ignores it.
	MarkDied func(error)
	// Exited, when set, closes once the holder is gone.
	Exited <-chan struct{}
	// Prompt types text as the agent's next prompt, and AwaitIdle waits for the
	// agent to take one. A deny reason travels this way where the holder has no
	// deny-reason op (Claude) or the keys only cancel (Codex). Nil Prompt drops
	// the reason.
	Prompt    func(text string) error
	AwaitIdle func() error
}

func (h HolderAnswerer) died(err error) error {
	if h.Died == nil {
		return err
	}
	return h.Died(err)
}

func (h HolderAnswerer) exitedErr() error { return h.died(errors.New("holder exited")) }

// sleep waits one poll, failing once the holder is gone.
func (h HolderAnswerer) sleep() error {
	select {
	case <-h.Exited:
		return h.exitedErr()
	case <-time.After(h.Poll):
		return nil
	}
}

// poll looks every Poll until done or timeout, failing once the holder is gone.
func (h HolderAnswerer) poll(timeout time.Duration, done func() (bool, error)) (bool, error) {
	deadline := time.Now().Add(timeout)
	for {
		ok, err := done()
		if err != nil || ok {
			return ok, err
		}
		if time.Now().After(deadline) {
			return false, nil
		}
		if err := h.sleep(); err != nil {
			return false, err
		}
	}
}

func (h HolderAnswerer) turnPassed(turn int) func() (bool, error) {
	return func() (bool, error) {
		_, now, err := h.Holder.Status()
		if err != nil {
			return false, h.died(err)
		}
		return now > turn, nil
	}
}

// WaitTurn waits up to timeout for the holder's Turn to pass turn. cancelled,
// when set, is checked before every look.
func (h HolderAnswerer) WaitTurn(turn int, timeout time.Duration, cancelled func() error) (bool, error) {
	passed := h.turnPassed(turn)
	return h.poll(timeout, func() (bool, error) {
		if cancelled != nil {
			if err := cancelled(); err != nil {
				return false, err
			}
		}
		return passed()
	})
}

// AnswerClaude presses Enter to allow a permission prompt or Esc to deny any
// dialog, and returns once Turn moved. Allow on any other dialog is
// ErrInvalidDecision: its options aren't known, but Esc always cancels it.
// Deny with a reason also sends the reason as claude's next prompt. With a
// RequestID, the screen is re-read first and anything but that approvable
// dialog is ErrRequestMismatch, before any key is sent.
func (h HolderAnswerer) AnswerClaude(a agentrunner.Answer) error {
	claude, turn, err := h.Holder.Status()
	if err != nil {
		return h.died(err)
	}
	if claude == nil || claude.Status != harness.ClaudeWaiting {
		return fmt.Errorf("%w: answer on a session that is not blocked", agentrunner.ErrNotReady)
	}
	if a.RequestID != "" {
		rows, _, err := h.Holder.Screen(0)
		if err != nil {
			return h.died(err)
		}
		if d := claudeui.ParseDialog(rows); !d.Approvable || d.ID != a.RequestID {
			return fmt.Errorf("%w: %s", agentrunner.ErrRequestMismatch, a.RequestID)
		}
	}
	var key string
	switch a.Decision {
	case agentrunner.DecisionAllow:
		if claude.WaitingFor != PermissionPrompt {
			return fmt.Errorf("%w: %q is not a permission prompt; deny cancels it",
				agentrunner.ErrInvalidDecision, claude.WaitingFor)
		}
		key = "\r"
	case agentrunner.DecisionDeny:
		if a.Text != "" {
			return h.denyWithReason(a.Text)
		}
		key = "\x1b"
	default:
		return fmt.Errorf("%w: %q", agentrunner.ErrInvalidDecision, a.Decision)
	}
	return h.sendAndConfirm(a.Decision, key, h.turnPassed(turn))
}

// answerClaudeKeys is AnswerClaude for the keys route. It takes the block from
// either status source, because a harness without a pid file reports through
// its watcher. The screen is the authority: a RequestID that is not the dialog
// on it is ErrRequestMismatch for either decision, and Allow needs the cursor
// on a first option that is exactly "Yes", so Enter can never pick a standing
// permission. Deny is Esc whatever the screen shows.
func (h HolderAnswerer) answerClaudeKeys(a agentrunner.Answer) error {
	if a.Decision != agentrunner.DecisionAllow && a.Decision != agentrunner.DecisionDeny {
		return fmt.Errorf("%w: %q", agentrunner.ErrInvalidDecision, a.Decision)
	}
	resp, err := h.Holder.StatusReply()
	if err != nil {
		return h.died(err)
	}
	w := resp.WatchedView()
	blocked := resp.Claude != nil && resp.Claude.Status == harness.ClaudeWaiting
	if w != nil {
		blocked = w.Status.State == harness.Blocked && w.Status.Blocked == harness.BlockedPermission
	}
	if !blocked {
		return fmt.Errorf("%w: answer on a session that is not blocked", agentrunner.ErrNotReady)
	}
	rows, _, err := h.Holder.Screen(0)
	if err != nil {
		return h.died(err)
	}
	v := claudeui.ReadDialog(rows)
	if a.RequestID != "" && v.ID != a.RequestID {
		return fmt.Errorf("%w: %s", agentrunner.ErrRequestMismatch, a.RequestID)
	}
	if err := allowGate(a.Decision, v.Kind == claudeui.DialogPermission && v.Cursor == 0 && v.PlainYes); err != nil {
		return err
	}
	key := "\x1b"
	if a.Decision == agentrunner.DecisionAllow {
		key = "\r"
	}
	moved := h.turnPassed(resp.Turn)
	if w != nil {
		moved = h.leftPermission
	}
	return h.sendAndConfirm(a.Decision, key, moved)
}

// allowGate is the keys route's policy: Allow needs a dialog the screen proves
// approvable. Deny always passes, as Esc only cancels.
func allowGate(decision agentrunner.Decision, approvable bool) error {
	if decision == agentrunner.DecisionAllow && !approvable {
		return fmt.Errorf("%w: %s", ErrNotApprovable, decision)
	}
	return nil
}

// AnswerSessionPermission answers the permission dialog of a gx session for
// the keys route, under allowGate for either agent.
func AnswerSessionPermission(c *HolderClient, dir string, kind agentrunner.Kind, a agentrunner.Answer, poll, grace time.Duration) error {
	h := HolderAnswerer{Holder: c, Dir: dir, Poll: poll, Grace: grace, gate: allowGate}
	if kind == harness.Codex {
		return h.AnswerCodex(a)
	}
	return h.answerClaudeKeys(a)
}

// denyWithReason prefers the holder's deny-reason op, which keeps Status
// blocked until claude takes the reason; between a bare Esc and the reason,
// a waiter would see idle and end the turn. A failed step leaves claude
// somewhere between the dialog and the reason, so the session is marked died.
func (h HolderAnswerer) denyWithReason(reason string) error {
	var err error
	if h.Holder.Supports(OpDenyReason) {
		err = h.died(h.Holder.DenyWithReason(reason))
	} else {
		err = h.escThenPrompt(reason)
	}
	if errors.Is(err, agentrunner.ErrSessionDied) && h.MarkDied != nil {
		h.MarkDied(err)
	}
	return err
}

// escThenPrompt is deny-reason over core ops, for a holder that predates the
// op: Esc, then the reason as a normal prompt once claude is idle.
func (h HolderAnswerer) escThenPrompt(reason string) error {
	if err := h.died(h.Holder.SendKeys("\x1b")); err != nil {
		return err
	}
	idle, err := h.poll(h.Grace, func() (bool, error) {
		claude, _, err := h.Holder.Status()
		if err != nil {
			return false, h.died(err)
		}
		return claude != nil && claude.Status == harness.ClaudeIdle, nil
	})
	if err != nil {
		return err
	}
	if !idle {
		return agentrunner.SessionDied("claude did not go idle after Esc")
	}
	return h.prompt(reason)
}

func (h HolderAnswerer) prompt(text string) error {
	if h.Prompt == nil {
		return nil
	}
	return h.Prompt(text)
}

// blockedOnPermission reports whether the watcher sees an agent blocked on an
// approval.
func (h HolderAnswerer) blockedOnPermission() (bool, error) {
	resp, err := h.Holder.StatusReply()
	if err != nil {
		return false, h.died(err)
	}
	w := resp.WatchedView()
	return w != nil && w.Status.State == harness.Blocked && w.Status.Blocked == harness.BlockedPermission, nil
}

func (h HolderAnswerer) CodexScreenDialog() (claudeui.Dialog, error) {
	rows, _, err := h.Holder.Screen(0)
	if err != nil {
		return claudeui.Dialog{}, h.died(err)
	}
	return codexui.ParseDialog(rows), nil
}

// AnswerCodex answers Codex's approval. With the hook's request in the agent
// dir the answer is a decision file; without one it is keys on the dialog the
// screen shows, and only a dialog the parser recognises. A RequestID that is
// not the current request is ErrRequestMismatch, before anything is sent.
func (h HolderAnswerer) AnswerCodex(a agentrunner.Answer) error {
	blocked, err := h.blockedOnPermission()
	if err != nil {
		return err
	}
	if !blocked {
		return fmt.Errorf("%w: answer on a session that is not blocked", agentrunner.ErrNotReady)
	}
	if a.Decision != agentrunner.DecisionAllow && a.Decision != agentrunner.DecisionDeny {
		return fmt.Errorf("%w: %q", agentrunner.ErrInvalidDecision, a.Decision)
	}
	req, hooked, err := ReadPermissionRequest(h.Dir)
	if err != nil {
		return err
	}
	if hooked {
		if a.RequestID != "" && a.RequestID != req.ID {
			return fmt.Errorf("%w: %s", agentrunner.ErrRequestMismatch, a.RequestID)
		}
		err = WritePermissionDecision(h.Dir, PermissionDecision{ID: req.ID, Allow: a.Decision == agentrunner.DecisionAllow, Reason: a.Text})
	} else {
		err = h.answerCodexByKeys(a)
	}
	if err != nil {
		return err
	}
	return h.confirm(a.Decision, h.leftPermission)
}

func (h HolderAnswerer) answerCodexByKeys(a agentrunner.Answer) error {
	d, err := h.CodexScreenDialog()
	if err != nil {
		return err
	}
	switch {
	case !d.Approvable && h.gate != nil:
		if err := h.gate(a.Decision, d.Approvable); err != nil {
			return err
		}
	case !d.Approvable, a.RequestID != "" && d.ID != a.RequestID:
		return fmt.Errorf("%w: %s", agentrunner.ErrRequestMismatch, a.RequestID)
	}
	key := codexui.DenyKey
	if a.Decision == agentrunner.DecisionAllow {
		key = codexui.AllowKey
	}
	if err := h.died(h.Holder.SendKeys(key)); err != nil {
		return err
	}
	if a.Decision != agentrunner.DecisionDeny || a.Text == "" {
		return nil
	}
	// The keys only cancel; the reason reaches the model as the next prompt.
	if h.AwaitIdle != nil {
		if err := h.AwaitIdle(); err != nil {
			return err
		}
	}
	return h.prompt(a.Text)
}

// leftPermission reports whether the agent left the approval.
func (h HolderAnswerer) leftPermission() (bool, error) {
	blocked, err := h.blockedOnPermission()
	return err == nil && !blocked, err
}

// sendAndConfirm sends key, then confirms the decision with moved.
func (h HolderAnswerer) sendAndConfirm(decision agentrunner.Decision, key string, moved func() (bool, error)) error {
	if err := h.died(h.Holder.SendKeys(key)); err != nil {
		return err
	}
	return h.confirm(decision, moved)
}

// confirm returns once moved reports the dialog gone, and ErrNotDelivered when
// Grace passes first.
func (h HolderAnswerer) confirm(decision agentrunner.Decision, moved func() (bool, error)) error {
	ok, err := h.poll(h.Grace, moved)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: %s left the dialog open", agentrunner.ErrNotDelivered, decision)
	}
	return nil
}
