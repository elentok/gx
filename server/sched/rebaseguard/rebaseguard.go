// Package rebaseguard is the launch guard of an epic that is rebasing.
package rebaseguard

import (
	"errors"
	"path/filepath"

	"github.com/elentok/gx/tickets"
)

// ErrRefused is why a launch did not start: the ticket's epic has rebase_state
// set. It is not a failure and not a pause; the ticket keeps its state, and an
// answered question keeps its answer for after the rebase.
var ErrRefused = errors.New("epic is rebasing: no agent is launched")

// Check is ErrRefused when ticket's epic has rebase_state set. An epic that
// cannot be read does not refuse.
func Check(epicsOf func(project string) ([]tickets.Epic, error), ticket tickets.Address) error {
	epics, err := epicsOf(ticket.Project)
	if err != nil {
		return nil
	}
	for _, e := range epics {
		if filepath.Base(e.Path) == ticket.Epic && e.RebaseState != "" {
			return ErrRefused
		}
	}
	return nil
}
