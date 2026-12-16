package ticketsvalidate

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/elentok/gx/tickets"
)

// sharedFollowUpNumbers reports every top-level number held by both a live
// follow-ups ticket and a follow-ups-archived ticket, on the archived ticket's
// path. It runs only in the whole-store validate: the duplicates that already
// exist are reported, never renumbered, so a per-ticket validate (and a store
// migration) must not fail on them.
func sharedFollowUpNumbers(projectDir string) error {
	epics, err := tickets.Load(projectDir)
	if err != nil {
		return err
	}
	live := map[int]tickets.Ticket{}
	for _, e := range epics {
		if e.Name == tickets.FollowUpsEpic {
			for _, t := range e.Tickets {
				if n, err := strconv.Atoi(t.Identifier); err == nil {
					live[n] = t
				}
			}
		}
	}
	var errs []error
	for _, e := range epics {
		if e.Name != tickets.ArchivedFollowUpsEpic {
			continue
		}
		for _, t := range e.Tickets {
			n, err := strconv.Atoi(t.Identifier)
			if l, ok := live[n]; err == nil && ok {
				errs = append(errs, fmt.Errorf("%s: %s/%s and %s/%s share number %d (follow-ups and follow-ups-archived share one number space)",
					t.Path, tickets.ArchivedFollowUpsEpic, t.Identifier, tickets.FollowUpsEpic, l.Identifier, n))
			}
		}
	}
	return errors.Join(errs...)
}
