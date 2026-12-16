package ticketsflow

import "github.com/elentok/gx/tickets"

// targetResolver resolves the targets of a "promoted to ..." note. Nothing
// loads until the first lookup, the live epics load once, the archived epics
// load only when a lookup needs them, and a load error comes back on that
// lookup and every later one.
type targetResolver struct {
	project, root string

	live, archive []tickets.Epic
	liveLoaded    bool
	archiveLoaded bool
	err           error
}

func (r *targetResolver) locate(a tickets.Address) (tickets.Location, error) {
	if !r.liveLoaded {
		r.liveLoaded = true
		r.live, r.err = tickets.LoadResolved(r.project, r.root)
	}
	if r.err != nil {
		return tickets.Location{}, r.err
	}
	return tickets.LocateWith(r.project, r.root, r.live, a, func() ([]tickets.Epic, error) {
		if !r.archiveLoaded {
			r.archiveLoaded = true
			r.archive, r.err = tickets.LoadArchivedResolved(r.project, r.root, r.live)
		}
		return r.archive, r.err
	})
}
