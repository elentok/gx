package merge

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// maxMergeTickets is how many merge tickets one run gets before the root pauses.
const maxMergeTickets = 3

// mergeTicketsThisRun counts e's merge tickets from the latest manual one
// onward, that one included; all of them when none is manual. The store is the
// count's only record, so a restart keeps it.
func mergeTicketsThisRun(e tickets.Epic) int {
	merges := make([]tickets.Ticket, 0)
	for _, t := range e.Tickets {
		if t.Type == string(schema.TypeMerge) {
			merges = append(merges, t)
		}
	}
	slices.SortFunc(merges, func(a, b tickets.Ticket) int {
		return cmp.Or(cmp.Compare(a.Number, b.Number), cmp.Compare(a.Identifier, b.Identifier))
	})
	for i := len(merges) - 1; i >= 0; i-- {
		if merges[i].Manual {
			return len(merges) - i
		}
	}
	return len(merges)
}

// hasManualMergeTicket reports whether e holds a merge ticket the manual
// trigger forked. Unmerged, such an epic merges whatever auto-ff-merge says:
// the rule reads the store, so a retry ticket finishing last still merges.
func hasManualMergeTicket(e tickets.Epic) bool {
	return slices.ContainsFunc(e.Tickets, func(t tickets.Ticket) bool {
		return t.Type == string(schema.TypeMerge) && t.Manual
	})
}

// ForkPRMerge brings the branch of root's conflicting pull request up to date,
// unless the branch is in use. Only a trunk conflict forks a merge ticket, which
// it queues. At the cap it forks none and stores "needs rebase" instead.
func (s *Merger) ForkPRMerge(root queue.RootRef) error {
	dir, repo, err := s.projects.Of(root.Project)
	if err != nil {
		return err
	}
	epics, err := tickets.LoadResolved(root.Project, dir)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return filepath.Base(e.Path) == root.Epic })
	if i < 0 {
		return fmt.Errorf("no epic %s", root)
	}
	_, _, target, err := s.EpicRefs(root.Project, epics, root.Epic, repo)
	if err != nil {
		return err
	}
	id, _, err := prUpdater{s}.rebase(root, repo, epics[i], target, false)
	// A held lock is a ticket merging into the branch: the next tick retries.
	if errors.Is(err, rlmerge.ErrRebaseLockTimeout) {
		return nil
	}
	if err != nil || id == "" {
		return err
	}
	return s.EnsureQueued(root, id)
}

// forkMergeTicket forks a merge ticket into e for its non-ff onto target and
// returns its id. At the cap, or when the write fails, it forks none and the
// caller pauses the root. A manual ticket, the manual trigger's, skips the cap.
// pr is set for an epic with a pull request, whose trunk is target.
func (s *Merger) forkMergeTicket(root queue.RootRef, repo string, e tickets.Epic, target string, manual bool, pr *prTips) string {
	if !manual && mergeTicketsThisRun(e) >= maxMergeTickets {
		return ""
	}
	// Without it the ticket is still worth forking: a local one gets the line
	// when it launches.
	point, err := startingPoint(repo, e)
	if err != nil {
		s.log.Warn("starting point", "root", root, "err", err)
	}
	_, id, err := ticketwrite.WriteNewTicket(e.Path, "", "merge", func(id string) (schema.Ticket, string) {
		tk := schema.Ticket{ID: schema.TicketID(id), Status: schema.StatusOpen, Type: schema.TypeMerge, Manual: manual}
		body := fmt.Sprintf("\n# %s — Merge %s onto %s\n\n## What to build\n\nRebase %s onto %s so it can fast-forward. The server merges it once this ticket is done.\n",
			id, root.Epic, target, root.Epic, target)
		switch {
		case pr != nil:
			body = prMergeBody(id, root.Epic, target, point, *pr)
		case point != "":
			body += startingPointNote(target, point)
		}
		return tk, body
	})
	if err != nil {
		s.log.Warn("fork merge ticket", "root", root, "err", err)
		return ""
	}
	s.log.Info("merge ticket forked", "root", root, "ticket", id, "manual", manual)
	s.events.Publish(wire.EventQueueChanged, root.String())
	return id
}
