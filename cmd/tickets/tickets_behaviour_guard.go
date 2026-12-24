package tickets

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
	"github.com/spf13/cobra"
)

// checkBehaviourReportGuard refuses a mock review fix's finished report that does
// not say whether it changed behaviour: that decides whether it gets a verify.
func checkBehaviourReportGuard(c *cobra.Command, path string) error {
	v, _ := c.Flags().GetString("iteration-status")
	if schema.IterationStatus(v) != schema.IterationStatusFinished || c.Flags().Changed("behaviour-changed") {
		return nil
	}
	ticket, err := schema.ParseTicket(path)
	if err != nil {
		return nil
	}
	data, err := mockreview.Load(filepath.Dir(filepath.Dir(path)))
	if err != nil {
		return err
	}
	if !slices.Contains(data.FixTickets, string(ticket.ID)) {
		return nil
	}
	return fmt.Errorf("%s: this ticket fixes the build after a mock review; report finished with --behaviour-changed yes|no (yes when what the screen does changed, no when only how it looks changed)", ticketref.TicketLabel(path))
}
