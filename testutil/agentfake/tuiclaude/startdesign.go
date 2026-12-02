package tuiclaude

import . "github.com/elentok/gx/testutil/agentfake"

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/elentok/gx/testutil/agentfake/startdesignplay"
)

// startDesignTurn plays the Start Design chat: the skill prompt proposes the
// card, a typed message edits it or, on yes, creates the Design.
func (t *tui) startDesignTurn(text string) error {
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
	playDesigner(t, cfg, path, func(p *startdesignplay.DesignPlayer) (msg string, err error) {
		if typed == "" || t.startDesign == nil {
			t.startDesign, msg, err = p.Propose(text)
			return msg, err
		}
		return p.React(t.startDesign, typed)
	})
	return nil
}

// resumeTicketsTurn plays the new session of a Design that resumes at Create tickets.
func (t *tui) resumeTicketsTurn(text string) error {
	t.prompt = text
	cfg, _ := LoadWorkerConfig(t.pid.Cwd)
	if err := t.setStatus(StatusBusy, ""); err != nil {
		return err
	}
	path, err := t.transcriptPath()
	if err != nil {
		return err
	}
	playDesigner(t, cfg, path, func(p *startdesignplay.DesignPlayer) (string, error) {
		return p.ResumeTickets(text)
	})
	return nil
}

// playDesigner runs play off the event loop, writes its message or error as the
// reply and ends the turn. A function, because tui is at its method limit.
func playDesigner(t *tui, cfg WorkerConfig, path string, play func(*startdesignplay.DesignPlayer) (string, error)) {
	go func() {
		msg, err := play(&startdesignplay.DesignPlayer{Gx: cfg.Gx, Env: cfg.Env, Dir: t.pid.Cwd})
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
