package server

import (
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/server/budget"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

// budgetHost is budget.Host: what the budget reads from the root.
type budgetHost struct{ s *Server }

// CodexIteration reaches s.limits at call time: it is built after the budget.
func (h budgetHost) CodexIteration(address string) (wire.IterationInfo, bool) {
	return h.s.limits.CodexIteration(address)
}

func (h budgetHost) PauseTicket(scratchDir string, addr tickets.Address, ticketPath string, kind events.Kind, reason string, run runs.Run) error {
	return h.s.writer.Pause(scratchDir, addr, ticketPath, kind, reason, run)
}

func (h budgetHost) WriteFollowUp(from tickets.Address, f budget.FollowUp) (string, error) {
	return h.s.recovery.WriteFollowUp(from, ticketwrite.FollowUp(f))
}
