package nativerunner

import (
	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/nativerunner/holder"
)

// codexPending is the approval a blocked Codex waits on, read from the dialog
// on the screen. nil when the screen is not a dialog gx may answer.
func (p *Pty) codexPending(ss *ptySession) (*agentrunner.Pending, error) {
	d, err := p.answerer(ss).CodexScreenDialog()
	if err != nil || !d.Approvable {
		return nil, err
	}
	return &agentrunner.Pending{ID: d.ID, Tool: d.Header, Description: d.Body}, nil
}

// answerer is the shared answer logic over ss's holder, with the queue's
// timings and its died mapping.
func (p *Pty) answerer(ss *ptySession) holder.HolderAnswerer {
	return holder.HolderAnswerer{
		Holder:    ss.holder,
		Poll:      p.pollInterval(),
		Grace:     p.promptGrace(),
		Died:      func(err error) error { return p.died(ss, err) },
		MarkDied:  func(err error) { p.reg.markDied(ss, err) },
		Exited:    ss.exited,
		Prompt:    func(text string) error { return p.Prompt(ss.session, text) },
		AwaitIdle: func() error { return p.turns().awaitIdle(ss) },
	}
}
