package storeseed

import "github.com/elentok/gx/tickets/ticketlog"

// SeedTicketLog appends events to the log of the ticket at ticketPath.
func SeedTicketLog(ticketPath string, events []ticketlog.LogEvent) error {
	for _, ev := range events {
		if _, err := ticketlog.AppendLog(ticketPath, ev); err != nil {
			return err
		}
	}
	return nil
}
