package spec

import (
	"fmt"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/tickets/ticketmove"
)

// backlogEpic is a backlog with n open tickets (draft and open alternating), from
// id first on, and claimed more that are not open.
func backlogEpic(sc *Scenario, name string, first, n, claimed int) {
	e := Epic{Project: project, Name: name}
	add := func(opts servertest.TicketOpts) {
		id := fmt.Sprintf("%02d", first+len(e.Tickets))
		e.Tickets = append(e.Tickets, Ticket{id, fmt.Sprintf("%s-%s", name, id), opts})
	}
	for i := range n {
		status := "open"
		if i%2 == 1 {
			status = "draft"
		}
		add(servertest.TicketOpts{Status: status})
	}
	for range claimed {
		add(servertest.TicketOpts{Status: "claimed", ClaimedAt: time.Now().UTC().Format(time.RFC3339)})
	}
	sc.Epics = append(sc.Epics, e)
	sc.EpicMeta[project+":"+name] = "status: open\nkind: backlog\n"
}

// backlogScenario seeds three backlogs with 11, 5 and 0 open tickets and, in the
// five-ticket one, a half-filled charting map for "Finish move".
func backlogScenario(sc *Scenario) {
	sc.EpicMeta = map[string]string{}
	sc.EpicBody = map[string]string{}
	backlogEpic(sc, "parser", 1, 11, 1)
	// Tickets 01 and 02 already moved into the map; 03 and 04 are still here.
	backlogEpic(sc, "sync", 3, 5, 0)
	backlogEpic(sc, "webui", 1, 0, 0)
	mapAddr := project + ":retry-work"
	sc.Epics = append(sc.Epics, Epic{project, "retry-work", []Ticket{
		{"01", "moved-01", servertest.TicketOpts{}}, {"02", "moved-02", servertest.TicketOpts{}},
	}})
	sc.EpicMeta[mapAddr] = "status: open\nkind: map\ndestination_unconfirmed: true\n"
	sc.EpicBody[mapAddr] = "# Retry work\n\n## Destination\n\nA provisional Destination for the \"Retry work\" theme of the \"sync\" backlog.\n\n## Notes\n\n" +
		ticketmove.StartDesignNotes(project, "sync", []string{"01", "02", "03", "04"})
}

// BacklogScenario is the backlog scenario: the Backlogs and the half-filled map,
// with a fake Start Design chat and no Triage.
func BacklogScenario() Scenario {
	sc := Scenario{Chat: true, Hold: true}
	backlogScenario(&sc)
	return sc
}
