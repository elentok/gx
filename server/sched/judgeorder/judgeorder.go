// Package judgeorder orders the Judges that wait for a free slot.
package judgeorder

import (
	"cmp"
	"slices"

	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

// Judge is an open Judge and the queue entry that keeps its root queued.
type Judge struct {
	Item    wire.QueueItem
	Ticket  tickets.Ticket
	Address tickets.Address
}

// Sort puts the Judges of urgent follow-ups first, and the older judge ticket
// first inside each class. A nil from orders by age alone.
func Sort(queued []Judge, from *judges.Judges) {
	urgent := urgentOf(queued, from)
	slices.SortFunc(queued, func(a, b Judge) int {
		return cmp.Or(
			compareUrgent(urgent[a.Address], urgent[b.Address]),
			a.Ticket.CreatedAt.Compare(b.Ticket.CreatedAt),
			cmp.Compare(a.Address.String(), b.Address.String()),
		)
	})
}

// urgentOf asks only when there is something to order, as it runs on every tick.
func urgentOf(queued []Judge, from *judges.Judges) map[tickets.Address]bool {
	if len(queued) < 2 || from == nil {
		return nil
	}
	addrs := make([]tickets.Address, len(queued))
	for i, j := range queued {
		addrs[i] = j.Address
	}
	return from.FollowUps.UrgentJudges(addrs)
}

func compareUrgent(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	default:
		return 1
	}
}
