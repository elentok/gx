package tuiclaude

import . "github.com/elentok/gx/testutil/agentfake"

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/elentok/gx/testutil/agentfake/startdesignplay"
)

// designerChat plays the designer of the Start Design chat and of a resumed
// Create tickets session.
type designerChat struct {
	t *tui
	// card is the card of the Start Design chat this fake runs; a plain typed
	// message then edits or approves it.
	card *startdesignplay.DesignCard
}

func newDesignerChat(t *tui) designerChat { return designerChat{t: t} }

// startDesignTurn plays the Start Design chat: the skill prompt proposes the
// card, a typed message edits it or, on yes, creates the Design.
func (d *designerChat) startDesignTurn(text string) error {
	t := d.t
	t.prompt = text
	cfg, _ := LoadWorkerConfig(t.pid.Cwd)
	if err := t.setStatus(StatusBusy, ""); err != nil {
		return err
	}
	path, err := t.transcriptPath()
	if err != nil {
		return err
	}
	typed := ""
	if !strings.HasPrefix(text, startdesignplay.StartDesignPromptPrefix) {
		typed = text
		if err := AppendMessage(path, "user", typed); err != nil {
			return err
		}
	}
	d.play(cfg, path, func(p *startdesignplay.DesignPlayer) (msg string, err error) {
		if typed == "" || d.card == nil {
			d.card, msg, err = p.Propose(text)
			return msg, err
		}
		return p.React(d.card, typed)
	})
	return nil
}

// resumeTicketsTurn plays the new session of a Design that resumes at Create tickets.
func (d *designerChat) resumeTicketsTurn(text string) error {
	t := d.t
	t.prompt = text
	cfg, _ := LoadWorkerConfig(t.pid.Cwd)
	if err := t.setStatus(StatusBusy, ""); err != nil {
		return err
	}
	path, err := t.transcriptPath()
	if err != nil {
		return err
	}
	d.play(cfg, path, func(p *startdesignplay.DesignPlayer) (string, error) {
		return p.ResumeTickets(text)
	})
	return nil
}

// play runs script off the event loop, writes its message or error as the reply
// and ends the turn.
func (d *designerChat) play(cfg WorkerConfig, path string, script func(*startdesignplay.DesignPlayer) (string, error)) {
	t := d.t
	go func() {
		msg, err := script(&startdesignplay.DesignPlayer{Gx: cfg.Gx, Env: cfg.Env, Dir: t.pid.Cwd})
		if err != nil {
			msg = fmt.Sprintf("Error: %v", err)
		}
		if err := AppendReply(path, t.opts.model, []map[string]any{{"type": "text", "text": msg}}); err != nil {
			fmt.Fprintln(os.Stderr, "fakeclaude designer:", err)
		}
		time.Sleep(DesignTurnTime)
		_ = SendControl(t.ctlPath, Control{Action: ActionFinish})
	}()
}
