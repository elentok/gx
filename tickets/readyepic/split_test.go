package readyepic_test

import (
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
)

func TestIsSplitPart(t *testing.T) {
	from := func(addr string) tickets.Ticket {
		return tickets.Ticket{OriginalAddress: schema.OriginalAddresses{addr}}
	}
	epic := tickets.Epic{Tickets: []tickets.Ticket{
		from("p:follow-ups/01"), from("p:follow-ups/01"), from("p:follow-ups/02"), {},
	}}

	for name, c := range map[string]struct {
		ticket tickets.Ticket
		want   bool
	}{
		"two tickets from one follow-up":    {epic.Tickets[0], true},
		"one ticket from its own follow-up": {epic.Tickets[2], false},
		"a ticket with no original":         {epic.Tickets[3], false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := readyepic.IsSplitPart(epic, c.ticket); got != c.want {
				t.Errorf("IsSplitPart = %v, want %v", got, c.want)
			}
		})
	}
}
