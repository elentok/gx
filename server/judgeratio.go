package server

import (
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketspec"
)

// judgeRatio is harness's work-to-estimate ratio over the tickets of every
// project in store: the live epics as loaded, and the archived ones from disk.
// An archive that cannot be read leaves its tickets out.
func judgeRatio(store string, live map[string][]tickets.Epic, harness string) float64 {
	var all []tickets.Ticket
	for _, epics := range live {
		for _, e := range epics {
			all = append(all, e.Tickets...)
		}
	}
	dirs, _ := tickets.ProjectDirs(store)
	for _, dir := range dirs {
		archived, _ := tickets.LoadArchived(dir)
		for _, e := range archived {
			all = append(all, e.Tickets...)
		}
	}
	return ticketspec.JudgeRatio(all, harness)
}
