package merge

import (
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/schedule"
	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

// StampHandMerged notices epics merged outside the server (gx merge or a plain
// git merge). Only a complete, unmerged epic with a queued root or a
// non-terminal ticket waiting on it is checked: the scope keeps idle cost flat
// as unmerged epics pile up under auto-ff-merge off. It reads the index, not
// the disk, so an out-of-scope epic costs no I/O at all.
func (s *Reconciler) StampHandMerged() {
	queued := map[queue.RootRef]bool{}
	for _, item := range s.queue.List() {
		if addr, err := tickets.ParseQueuedAddress(item.Address); err == nil {
			queued[queue.RootOf(addr)] = true
		}
	}
	dirs, err := tickets.ProjectDirs(s.cfg.TicketStore)
	if err != nil {
		return
	}
	var sources map[string]bool // computed once, only when an epic needs it
	for _, dir := range dirs {
		project := tickets.ProjectName(dir)
		epics, ok := s.idx.EpicsOf(dir)
		if !ok {
			continue
		}
		var waited map[string]bool
		for _, e := range epics {
			// A PR epic is stamped by the PR-merged watcher or Mark as merged, never by its branch being an ancestor.
			if !e.HoldsLoopWork() || e.PRNumber != 0 || !e.MergedAt.IsZero() {
				continue
			}
			root := queue.RootRef{Project: project, Epic: e.Name}
			removed := s.queue.Removed(root)
			if e.CompletedAt.IsZero() {
				// A removed epic held back by a trunk-conflict ticket is never retried by a claim.
				if removed && schedule.AllDone(e) {
					s.completeStranded(root, e)
				}
				continue
			}
			if !queued[root] && !removed {
				if waited == nil {
					waited = tickets.EpicsWaitedOn(project, epics)
				}
				if !waited[e.Name] {
					if sources == nil {
						sources = s.liveSourceEpics(dirs)
					}
					if !sources[root.String()] {
						continue
					}
				}
			}
			s.stampIfMerged(root, epics, e)
		}
	}
}

// completeStranded finishes a removed, all-done epic that never got completed_at.
// It reads the stamp fresh: the index may lag a finish that just completed.
func (s *Reconciler) completeStranded(root queue.RootRef, e tickets.Epic) {
	if !tickets.LoadEpicTicketMD(e.Path).CompletedAt.IsZero() {
		return
	}
	one := ralphloop.OneIteration{Epic: root.Epic, Ticket: LowestTicket(e)}
	s.guards.GoSettle(func() { s.merger.CompleteRootIfDone(root, one) })
}

// liveSourceEpics returns the project:epic refs that a non-terminal follow-up,
// in any project, records as its source. The judge waits for those epics to
// merge. It reads the index only.
func (s *Reconciler) liveSourceEpics(dirs []string) map[string]bool {
	refs := map[string]bool{}
	for _, dir := range dirs {
		epics, ok := s.idx.EpicsOf(dir)
		if !ok {
			continue
		}
		for _, e := range epics {
			for _, t := range e.Tickets {
				if t.IsTerminal() {
					continue
				}
				for _, ref := range t.SourceEpics {
					refs[ref] = true
				}
			}
		}
	}
	return refs
}

// stampIfMerged stamps merged_at on e once its branch is an ancestor of its
// target, and dequeues its root if one is still queued (a root pause). It
// re-reads the stamp under the trunk's lock, so a server merge racing it sends
// the only notice. A held lock skips this tick: a poll never queues behind a
// merge, and the next tick checks again.
func (s *Reconciler) stampIfMerged(root queue.RootRef, epics []tickets.Epic, e tickets.Epic) {
	dir, repo, err := s.projects.Of(root.Project)
	if err != nil {
		return
	}
	t, _, target, err := s.merger.EpicRefs(root.Project, epics, e.Name, repo)
	if err != nil {
		return
	}
	unlock, ok := s.guards.Trunks.TryLock(repo, target)
	if !ok {
		return
	}
	removed := s.stampMerged(root, e, repo, target)
	unlock()
	// A hand Mark as merged sends no notice: the person did the merge.
	if removed && !hasEntry(e.Path, prflow.KindMarkedMerged) {
		s.merger.notifyEpicOutcome(root.Project, dir, ralphloop.OneIteration{Epic: e.Name, Ticket: t}, e, true)
	}
}

// epicBranchRef is the ref of the epic's own branch: the first of its listed
// branch, branch_name and folder name that exists. A hand-built epic need not
// have a branch named after its folder. With none present it is the folder's
// ref, so a missing branch fails as before.
func epicBranchRef(repo string, e tickets.Epic) string {
	for _, name := range []string{e.SliceBranch(), e.Branch(), e.Name} {
		if ref := "refs/heads/" + name; git.RefExists(repo, ref) {
			return ref
		}
	}
	return "refs/heads/" + e.Name
}

// stampMerged is stampIfMerged under the trunk lock. It reports whether it
// dequeued the root, the one case that sends a notice.
func (s *Reconciler) stampMerged(root queue.RootRef, e tickets.Epic, repo, target string) (removed bool) {
	// Read fresh: a stash-merge may have cleared completed_at since the poll's
	// snapshot, and its epic is not merged until the trunk-conflict ticket is done.
	if fresh := tickets.LoadEpicTicketMD(e.Path); !fresh.MergedAt.IsZero() || fresh.CompletedAt.IsZero() {
		return false
	}
	ref := epicBranchRef(repo, e)
	if merged, err := s.mergedProbe(repo, ref, target); err != nil || !merged {
		return false
	}
	added, deleted, err := rlmerge.EpicTrailerLines(repo, ref, e)
	s.merger.stampMergedEpic(root, e, added, deleted, err)
	base, tip := rangeOf(s.log, root, e, repo, target, mergedByHand, "")
	s.merger.StampEpicRange(root, e.Path, base, tip, "merged_at")
	s.log.Info("epic merged outside the server", "root", root, "target", target)
	removed, err = s.queue.RemoveRoot(root)
	if err != nil {
		s.log.Warn("dequeue merged root", "root", root, "err", err)
		return false
	}
	if removed {
		s.events.Publish(wire.EventQueueChanged, root.String())
		s.events.Publish(wire.EventRootCompleted, root.String())
	}
	return removed
}
