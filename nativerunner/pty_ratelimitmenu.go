package nativerunner

import (
	"errors"
	"fmt"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/claudeui"
)

// closeRateLimitMenu closes claude's usage limit menu before a prompt is typed.
// Any other dialog gets no key: the prompt's own wait refuses it. A lone Esc,
// not Interrupt, whose Ctrl+C is for a cancelled turn.
func (t ptyTurn) closeRateLimitMenu(ss *ptySession) error {
	resp, err := ss.holder.StatusReply()
	if err != nil {
		return t.p.died(ss, err)
	}
	if resp.Claude == nil || !resp.Claude.DialogOpen() {
		return nil
	}
	rows, _, err := ss.holder.Screen(0)
	if err != nil {
		return t.p.died(ss, err)
	}
	if !claudeui.ParseRateLimitMenu(rows) {
		return nil
	}
	if err := ss.holder.SendKeys("\x1b"); err != nil {
		return t.p.died(ss, err)
	}
	deadline := time.Now().Add(t.p.WaitN())
	for resp.Claude != nil && resp.Claude.DialogOpen() {
		if time.Now().After(deadline) {
			return fmt.Errorf("%w: usage limit menu still open after %s", agentrunner.ErrNotReady, t.p.WaitN())
		}
		select {
		case <-ss.exited:
			return t.p.died(ss, errors.New("holder exited"))
		case <-time.After(t.p.pollInterval()):
		}
		if resp, err = ss.holder.StatusReply(); err != nil {
			return t.p.died(ss, err)
		}
	}
	return nil
}
