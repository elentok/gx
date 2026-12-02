package tuiclaude

import . "github.com/elentok/gx/testutil/agentfake"

import (
	"errors"
	"os"

	"github.com/elentok/gx/testutil/claudefake"
)

// These are functions, not methods: tui is at its method limit.

// loginTicketPath holds the ticket of a login-turns session. --resume keeps the
// session id, so a relaunched fake finds it.
func loginTicketPath(t *tui) string {
	return TUIControlPath(t.opts.home, t.pid.SessionID) + ".login-turns"
}

// loginTicket is the session's login-turns ticket and its worker config; ok is
// false for any other session.
func loginTicket(t *tui) (address string, cfg WorkerConfig, ok bool, err error) {
	raw, err := os.ReadFile(loginTicketPath(t))
	if errors.Is(err, os.ErrNotExist) {
		return "", WorkerConfig{}, false, nil
	}
	if err != nil {
		return "", WorkerConfig{}, false, err
	}
	cfg, err = LoadWorkerConfig(t.pid.Cwd)
	return string(raw), cfg, err == nil, err
}

// launchLoginTurns is the launch turn: it commits and stays busy. The caller
// has written the prompt's user record.
func launchLoginTurns(t *tui, address string) error {
	if err := CommitOnce(address); err != nil {
		return err
	}
	if err := os.WriteFile(loginTicketPath(t), []byte(address), 0o644); err != nil {
		return err
	}
	return t.setStatus(StatusBusy, "")
}

// continueLoginTurns answers a later plain prompt with a turn that ends at once.
func continueLoginTurns(t *tui, text, address string, cfg WorkerConfig) error {
	t.prompt = text
	if err := startUserTurn(t, text); err != nil {
		return err
	}
	return loginTurn(t, cfg, address)
}

// loginTurn ends the busy turn as the fake login says: on an error line, or by
// finishing the ticket.
func loginTurn(t *tui, cfg WorkerConfig, address string) error {
	failure, failed, err := claudefake.TicketTurnError(address)
	if err != nil {
		return err
	}
	if failed {
		return endWithAPIError(t, failure)
	}
	go t.work(cfg, address)
	return nil
}
