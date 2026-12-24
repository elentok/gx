package merge

import (
	"fmt"
	"strings"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/schema"
)

// EpicStashMerge is the "Stash, merge and restore" verb for an epic paused
// dirty-trunk: it backs up the clashing uncommitted files, fast-forwards the
// target and puts the files back with conflict markers, committing nothing. A
// trunk-conflict ticket carries the resolution; until it is done the epic is
// not merged.
func (s *Landing) EpicStashMerge(req wire.QueueRequest) (wire.QueueResult, error) {
	m, err := s.merger.loadMergeEpic(req)
	if err != nil {
		return mergeVerbError(err)
	}
	// The stored block outlives the pull request (see tickets.Epic.DirtyTrunkSuperseded).
	if m.epic.DirtyTrunkSuperseded() {
		return queue.Refusal(wire.ReasonHasPR, fmt.Sprintf("%s has PR #%d: merge it on GitHub", m.root, m.epic.PRNumber)), nil
	}
	prKind := m.epic.MergeBlockKind == string(events.PRDirtyTrunk)
	if m.epic.MergeBlockKind != string(events.DirtyTrunk) && !prKind {
		return queue.Refusal(wire.ReasonNotDirtyTrunk, m.root.String()+" is not paused on a dirty trunk"), nil
	}
	first, _, target, err := s.merger.EpicRefs(m.root.Project, m.epics, m.root.Epic, m.repo)
	if err != nil {
		return wire.QueueResult{}, err
	}
	if prKind {
		return s.prStashMerge(m, target)
	}
	one := ralphloop.OneIteration{Epic: m.root.Epic, Ticket: first}
	unlock := s.guards.LockTrunkMerge(m.root.String(), m.repo, target)
	res, d, err := s.stashMergeLocked(m, one, target)
	unlock()
	if err != nil {
		return wire.QueueResult{}, err
	}
	// The files restored cleanly: this was an ordinary merge after all.
	if d != nil {
		return s.merger.actOnMerge(m.root, one, m.dir, m.epic, *d), nil
	}
	return res, nil
}

// prStashMerge is Stash, merge and restore for a merged pull request: it sets
// the clashing files aside, fast-forwards Trunk to origin and puts them back, with
// conflict markers where they clash, then stamps the epic like any Trunk update.
func (s *Landing) prStashMerge(m mergeEpicRef, target string) (wire.QueueResult, error) {
	unlock := s.guards.LockTrunkMerge(m.root.String(), m.repo, target)
	res, err := s.prStashMergeLocked(m, target)
	unlock()
	if err != nil || res != nil {
		return derefResult(res), err
	}
	s.merger.retryTrunkUpdate(m)
	return wire.QueueResult{}, nil
}

func derefResult(r *wire.QueueResult) wire.QueueResult {
	if r == nil {
		return wire.QueueResult{}
	}
	return *r
}

// prStashMergeLocked is prStashMerge's work under the trunk lock; a refusal is
// returned when there is nothing to stash.
func (s *Landing) prStashMergeLocked(m mergeEpicRef, target string) (*wire.QueueResult, error) {
	if r := epicMergeRefusal(s.log, m.root, m.epic, m.repo); r != nil {
		return r, nil
	}
	if err := git.Fetch(m.repo, "origin"); err != nil {
		return nil, err
	}
	repo, dir, err := checkoutDirFor(m.repo, target)
	if err != nil {
		return nil, err
	}
	remote := "refs/remotes/origin/" + target
	if ff, err := git.IsAncestor(m.repo, "refs/heads/"+target, remote); err != nil {
		return nil, err
	} else if !ff {
		r := queue.Refusal(wire.ReasonLocalAhead, target+" has commits that are not on origin/"+target+", so it cannot fast-forward")
		return &r, nil
	}
	clashing := clashingBetween(repo.Root, dir, "refs/heads/"+target, remote)
	if len(clashing) == 0 {
		r := queue.Refusal(wire.ReasonNotDirtyTrunk, "no uncommitted file on "+target+" clashes any more; merge again")
		return &r, nil
	}
	snapshot, err := git.SnapshotPaths(dir, clashing)
	if err != nil {
		return nil, err
	}
	tree, _, err := git.MergeSnapshotMarked(dir, snapshot, remote)
	if err != nil {
		return nil, err
	}
	_, _, _, err = s.landWithRestore(repo.Root, dir, m.root.Epic, remote, target, snapshot, tree, clashing,
		"restore after failed stash-merge", "fast-forwarded")
	return nil, err
}

// stashMergeLocked is epicStashMerge's work under the target's trunk lock. A
// decision is returned when the clashing files restore without conflict, so the
// caller finishes an ordinary merge instead.
func (s *Landing) stashMergeLocked(m mergeEpicRef, one ralphloop.OneIteration, target string) (wire.QueueResult, *mergeDecision, error) {
	root, e, epic := m.root, m.epic, m.root.Epic
	if r := epicMergeRefusal(s.log, root, e, m.repo); r != nil {
		return *r, nil, nil
	}
	repo, dir, err := checkoutDirFor(m.repo, target)
	if err != nil {
		return wire.QueueResult{}, nil, err
	}
	if ff, err := git.IsAncestor(m.repo, target, "refs/heads/"+epic); err != nil {
		return wire.QueueResult{}, nil, err
	} else if !ff {
		return queue.Refusal(wire.ReasonNeedsRebase, fmt.Sprintf("%s is not a fast-forward of %s; merge again to rebase it", epic, target)), nil, nil
	}
	// Recomputed now: the files may have changed since the pause.
	clashing := clashingFiles(repo.Root, dir, target, epic)
	if len(clashing) == 0 {
		return queue.Refusal(wire.ReasonNotDirtyTrunk, "no uncommitted file on "+target+" clashes any more; merge again"), nil, nil
	}
	snapshot, err := git.SnapshotPaths(dir, clashing)
	if err != nil {
		return wire.QueueResult{}, nil, err
	}
	tree, clean, err := git.MergeSnapshotMarked(dir, snapshot, "refs/heads/"+epic)
	if err != nil {
		return wire.QueueResult{}, nil, err
	}
	if clean {
		d, err := s.merger.epicMergeLocked(root, one, m.repo, m.epics, e, target)
		return wire.QueueResult{}, &d, err
	}
	// The squash keeps the branch's files, so tree still holds.
	if err := squashEpic(repo, m.epics, epic, target, s.projects.MergeLockDir); err != nil {
		return wire.QueueResult{}, nil, err
	}
	ref, now, _, err := s.landWithRestore(repo.Root, dir, epic, epic, target, snapshot, tree, clashing,
		"restore after failed stash-merge", "fast-forwarded")
	if err != nil {
		return wire.QueueResult{}, nil, err
	}
	return s.recordTrunkConflict(m, one, target, ref, clashing, now)
}

// recordTrunkConflict writes down a stash-merge that left conflict markers: the
// epic fields, the run log and the trunk-conflict ticket. The root gets no
// merged_at and no completed_at, so it stays queued and dependent epics wait.
func (s *Landing) recordTrunkConflict(m mergeEpicRef, one ralphloop.OneIteration, target, ref string, files []string, now time.Time) (wire.QueueResult, *mergeDecision, error) {
	root, e := m.root, m.epic
	err := epicstamp.StampEpicFields(e.Path, map[string]any{
		"trunk_fast_forwarded_at": now.UTC(),
		"trunk_conflict_backup":   ref,
		"trunk_conflict_files":    files,
	})
	if err != nil {
		return wire.QueueResult{}, nil, fmt.Errorf("stamp %s: %w", root, err)
	}
	s.merger.clearMergeBlock(root, e.Path)
	if err := epicstamp.ClearEpicFields(e.Path, "completed_at"); err != nil {
		return wire.QueueResult{}, nil, fmt.Errorf("clear completed_at of %s: %w", root, err)
	}
	_ = runlog.AppendEvent(m.dir, root.Epic, runlog.Event{
		Time: now, Type: string(events.TrunkConflictOpened), Reason: strings.Join(files, ", "), BackupRef: ref,
	})
	_, id, err := ticketwrite.WriteNewTicket(e.Path, "", "trunk-conflict", func(id string) (schema.Ticket, string) {
		tk := schema.Ticket{ID: schema.TicketID(id), Status: schema.StatusOpen, Type: schema.TypeTrunkConflict}
		body := fmt.Sprintf("\n# %s — Resolve the conflicts on %s\n\n## What to build\n\n"+
			"\"Stash, merge and restore\" fast-forwarded %s to %s and put your uncommitted changes back. These files hold conflict markers in the checkout of %s and nothing is committed:\n\n%s\n\n"+
			"Your changes before the merge are kept in the backup ref `%s`.\n",
			id, target, target, root.Epic, target, bulletList(files), ref)
		return tk, body
	})
	if err != nil {
		return wire.QueueResult{}, nil, fmt.Errorf("add trunk-conflict ticket to %s: %w", root, err)
	}
	// The poller must not read the old index: it still shows the epic completed
	// and, with main now at its tip, merged by hand.
	s.idx.Rescan()
	if err := s.merger.ensureRootQueued(root, one.Ticket); err != nil {
		s.log.Warn("queue root after stash-merge", "root", root, "err", err)
	}
	s.log.Info("stash-merge left conflicts", "root", root, "ticket", id, "backup", ref)
	s.events.Publish(wire.EventQueueChanged, root.String())
	return wire.QueueResult{TrunkConflict: tickets.Address{Project: root.Project, Epic: root.Epic, ID: id}.String()}, nil, nil
}

func bulletList(items []string) string {
	lines := make([]string, len(items))
	for i, it := range items {
		lines[i] = "- `" + it + "`"
	}
	return strings.Join(lines, "\n")
}
