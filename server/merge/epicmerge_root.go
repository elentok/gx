package merge

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/schedule"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/mockreview"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/queue"
	srvrecovery "github.com/elentok/gx/server/recovery"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/epicstats"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketgit"
	"github.com/elentok/gx/tickets/ticketmigrate"
)

// CompleteRootIfDone merges the root's feature branch once every ticket in its
// epic is done, then dequeues it. A branch that needs a rebase gets a merge
// ticket instead, or pauses the root at the cap. With auto-merge off (see
// AutoFFMerge) and no manual merge ticket in the epic, the
// branch is left alone: the root is dequeued as complete and a person runs gx-merge.
// completed_at marks the epic's final outcome: with auto-merge on that is
// the merge or the pause, not all-done. An epic with nothing to merge is merged
// as it stands, whatever auto-merge says.
func (s *Merger) CompleteRootIfDone(root queue.RootRef, one ralphloop.OneIteration) {
	// The one-offs epic is a standing inbox: it never merges, merges or retros.
	if root.Epic == queue.OneOffsEpic {
		return
	}
	project := root.Project
	dir, repo, err := s.projects.Of(project)
	if err != nil {
		s.log.Warn("complete root", "root", root, "err", err)
		return
	}
	epics, err := tickets.LoadResolved(project, dir)
	if err != nil {
		s.log.Warn("complete root", "root", root, "err", err)
		return
	}
	for _, e := range epics {
		if filepath.Base(e.Path) == one.Epic && schedule.AllDone(e) && !mockreview.Missing(s.log, e) {
			s.completeEpic(root, one, dir, repo, epics, e)
		}
	}
}

// completeEpic is completeRootIfDone for the all-done epic e. The merge decides
// under its trunk's lock, so a second merge into that trunk sees the first one's
// result; notices and the retro go after unlock, so claiming elsewhere never
// waits on them.
//
// Without refs there is no target, so the merge locks the epic itself: mergeEpic
// pauses it the way mergeRoot does, and two finishes still can't both stamp.
func (s *Merger) completeEpic(root queue.RootRef, one ralphloop.OneIteration, dir, repo string, epics []tickets.Epic, e tickets.Epic) {
	_, _, target, err := s.EpicRefs(root.Project, epics, one.Epic, repo)
	lockKey := mergeLockKey(root, target, err)
	if err == nil && !s.queue.Removed(root) {
		// A removed epic has no merge to make, so it never waits on a hold.
		if holder := s.trunkConflictHolder(root.Project, epics, repo, target, one.Epic); holder != "" {
			// Not a pause: the root stays queued and claimRoot retries once the ticket is done.
			s.guards.HeldMerges.Set(root.String(), true)
			s.log.Info("land waits for a trunk-conflict ticket", "root", root, "holder", holder, "target", target)
			return
		}
	}
	unlock := s.guards.LockTrunkMerge(root.String(), repo, lockKey)
	d := s.mergeEpic(root, one, repo, epics, e, target, false)
	unlock()
	s.actOnMerge(root, one, dir, e, d)
}

// mergeLockKey is the trunk-lock key of root's merge: its target, or the epic
// itself when epicRefs failed (refsErr), so two finishes still can't both stamp.
func mergeLockKey(root queue.RootRef, target string, refsErr error) string {
	if refsErr != nil {
		return "epic:" + root.String()
	}
	return target
}

// trunkConflictHolder is the epic, other than self, whose open trunk-conflict
// ticket has an agent editing target's checkout; "" when there is none. A land
// into target would change files under that agent, so it waits.
func (s *Merger) trunkConflictHolder(project string, epics []tickets.Epic, repo, target, self string) string {
	for _, e := range epics {
		if e.Name == self || !slices.ContainsFunc(e.Tickets, func(t tickets.Ticket) bool {
			return t.Type == string(schema.TypeTrunkConflict) && !e.RenderedStatus(t).Terminal()
		}) {
			continue
		}
		if _, _, held, err := s.EpicRefs(project, epics, e.Name, repo); err == nil && held == target {
			return e.Name
		}
	}
	return ""
}

// RetryHeldMerge merges root again once the trunk-conflict ticket that held its
// merge is gone. The hold lives in memory only: a server restart forgets it.
func (s *Merger) RetryHeldMerge(root queue.RootRef, e tickets.Epic, epics []tickets.Epic, repo string) {
	if !s.guards.HeldMerges.Has(root.String()) {
		return
	}
	_, _, target, err := s.EpicRefs(root.Project, epics, root.Epic, repo)
	if err == nil && s.trunkConflictHolder(root.Project, epics, repo, target, root.Epic) != "" {
		return
	}
	s.guards.HeldMerges.Set(root.String(), false)
	one := ralphloop.OneIteration{Epic: root.Epic, Ticket: LowestTicket(e)}
	s.guards.GoSettle(func() { s.CompleteRootIfDone(root, one) })
}

// mergeOutcome is how a merge ended; the zero value is a refusal with nothing
// to act on.
type mergeOutcome int

const (
	outcomeNone mergeOutcome = iota
	// outcomeMerged: the epic merged (or had nothing to merge) and was dequeued.
	outcomeMerged
	// outcomeCompleted: all-done with auto-ff-merge off; the branch is left alone.
	outcomeCompleted
	outcomePaused
	// outcomeMergeTicket: a non-ff forked a merge ticket; the root stays queued.
	outcomeMergeTicket
	// outcomeAlreadyMerged: merged elsewhere and already dequeued.
	outcomeAlreadyMerged
	// outcomePRRebase: a PR epic's branch is rebased and pushed, outside the
	// trunk lock since that talks to origin.
	outcomePRRebase
)

// mergeDecision is what mergeEpic decided under the lock, for its caller to act
// on after unlock. first is set only for the caller that made the
// completed_at or merged_at stamp transition: that keeps the retro and the
// epic notice once-only without holding the lock around them.
type mergeDecision struct {
	result  wire.QueueResult
	outcome mergeOutcome
	first   bool
}

// completed reports whether the root left the queue as a final outcome.
func (d mergeDecision) completed() bool {
	return d.outcome == outcomeMerged || d.outcome == outcomeCompleted
}

// sendNotice: a merge always speaks, as an epic merged elsewhere notifies with
// its dequeue. A pause with a kind waits on a person's fix, so its chat notice
// goes every time; a needs-rebase pause and a completion are the epic's outcome
// and speak only when their stamp is new.
func (d mergeDecision) sendNotice() bool {
	switch d.outcome {
	case outcomeMerged:
		return true
	case outcomeCompleted:
		return d.first
	case outcomePaused:
		return d.result.PauseKind != string(events.NeedsRebase) || d.first
	}
	return false
}

func (d mergeDecision) submitRetro() bool {
	switch d.outcome {
	case outcomeMerged, outcomeCompleted, outcomePaused, outcomeAlreadyMerged:
		return d.first
	}
	return false
}

func pauseDecision(first bool, reason string, kind events.Kind) mergeDecision {
	return mergeDecision{
		result:  wire.QueueResult{Paused: true, PauseKind: string(kind), Message: reason},
		outcome: outcomePaused,
		first:   first,
	}
}

// mergeEpic is completeEpic's work under target's trunk lock: stamps, git and
// the dequeue. force merges with auto-ff-merge off: the manual trigger's direct
// merge.
func (s *Merger) mergeEpic(root queue.RootRef, one ralphloop.OneIteration, repo string, epics []tickets.Epic, e tickets.Epic, target string, force bool) mergeDecision {
	project := root.Project
	// A stored block is the last merge's; this merge decides afresh, and a new
	// pause writes it again.
	s.clearMergeBlock(root, e.Path)
	fresh := tickets.LoadEpicTicketMD(e.Path)
	already := !fresh.MergedAt.IsZero()
	first := fresh.CompletedAt.IsZero()
	merged := true
	switch {
	case already:
		if first {
			s.StampEpic(root, e.Path, "completed_at")
		}
	case e.PRNumber == 0 && s.NothingToMerge(project, epics, one, repo):
		s.stampMergedEpic(root, e, 0, 0, nil)
		rangeBase, rangeTip := rangeOf(s.log, root, e, repo, target, mergedByHand, "")
		s.StampEpicRange(root, e.Path, rangeBase, rangeTip, "merged_at", "completed_at")
		first = true
	// An epic with a PR is merged on GitHub by a person, never here. A removed
	// epic is merged only by the Person's own Merge (force).
	case e.PRNumber == 0 && (force || !s.queue.Removed(root) && (s.AutoFFMerge(project, fresh) || hasManualMergeTicket(e))):
		trunkBefore, revErr := git.RevParse(repo, "refs/heads/"+target)
		pause := s.mergeRoot(project, epics, one, repo)
		// A non-ff below the cap is not an outcome: the merge ticket makes the
		// epic not all-done, so the root stays queued and its finish merges again.
		// The ticket is never manual, even under force: it counts against the cap.
		if pause.reason != "" && pause.kind == events.NeedsRebase {
			if id := s.forkMergeTicket(root, repo, e, target, false, nil); id != "" {
				return mergeDecision{result: wire.QueueResult{MergeTicket: tickets.Address{Project: project, Epic: root.Epic, ID: id}.String()}, outcome: outcomeMergeTicket}
			}
		}
		if pause.reason != "" {
			s.StampEpic(root, e.Path, "completed_at")
			s.storeMergeBlock(root, e.Path, pause)
			return pauseDecision(first, pause.reason, pause.kind)
		}
		var added, removed int
		countErr := revErr
		if countErr == nil {
			added, removed, countErr = git.DiffLines(repo, trunkBefore, "refs/heads/"+target)
		}
		s.stampMergedEpic(root, e, added, removed, countErr)
		if revErr != nil {
			s.log.Warn("read merge range, stamping no range", "root", root, "err", revErr)
			trunkBefore = ""
		}
		rangeBase, rangeTip := rangeOf(s.log, root, e, repo, target, mergedByGx, trunkBefore)
		s.StampEpicRange(root, e.Path, rangeBase, rangeTip, "merged_at", "completed_at")
		// On the settle group: it takes the worktree lock, which the merge must not wait on.
		s.guards.GoSettle(func() { s.removeLeftoverWorktrees(repo, e) })
		first = true
	default:
		s.StampEpic(root, e.Path, "completed_at")
		merged = false
	}
	d := mergeDecision{result: wire.QueueResult{Merged: merged}, outcome: outcomeCompleted, first: first}
	if merged {
		d.outcome = outcomeMerged
	}
	// e may be stale: keep new work (Try again) on an unmerged epic queued.
	removed, err := queue.RemoveRootIf(s.queue, root, func() bool { return merged || schedule.AllDone(tickets.LoadEpicAt(e.Path)) })
	if err != nil {
		s.log.Warn("dequeue completed root", "root", root, "err", err)
	} else if removed {
		s.events.Publish(wire.EventQueueChanged, root.String())
	}
	// An epic merged elsewhere notifies with the dequeue, so a double merge sends one.
	if already && !removed {
		d.outcome = outcomeAlreadyMerged
	}
	return d
}

// removeLeftoverWorktrees removes the iteration worktrees that paused or
// cancelled tickets of the merged epic left behind. Only that epic's: another
// epic's iteration worktree may hold a running agent. A failure is logged: the
// merge already happened.
func (s *Merger) removeLeftoverWorktrees(repo string, e tickets.Epic) {
	d := s.projects.DefaultDeps()
	for _, t := range e.Tickets {
		if err := worktree.RemoveIterationWorktree(d, repo, e.Name, t.Identifier); err != nil {
			s.log.Warn("remove leftover iteration worktree", "epic", e.Name, "ticket", t.Identifier, "err", err)
		}
	}
}

// actOnMerge sends d's notices and retro. It runs after the trunk lock is
// released, and returns d's result.
func (s *Merger) actOnMerge(root queue.RootRef, one ralphloop.OneIteration, dir string, e tickets.Epic, d mergeDecision) wire.QueueResult {
	if d.result.Paused {
		s.pauseRoot(root, one, dir, e, d)
	} else if d.sendNotice() {
		s.notifyEpicOutcome(root.Project, dir, one, e, d.result.Merged)
	}
	if d.submitRetro() {
		s.submitRetro(root, dir, e)
	}
	// Last, so a watcher of root-completed sees the retro already filed.
	if d.completed() {
		s.events.Publish(wire.EventRootCompleted, root.String())
	}
	return d.result
}

// pauseRoot reports the pause of e's all-done root.
func (s *Merger) pauseRoot(root queue.RootRef, one ralphloop.OneIteration, dir string, e tickets.Epic, d mergeDecision) {
	project := root.Project
	reason, kind := d.result.Message, d.result.PauseKind
	s.events.PublishEvent(wire.Event{Type: wire.EventRootPaused, Address: root.String(), Kind: kind, Level: wire.EventLevelWarning, Message: reason})
	s.log.Warn("root paused", "root", root, "kind", kind, "reason", reason)
	if !d.sendNotice() {
		return
	}
	if s.chat != nil {
		s.chat.RootPause(project, s.projects.ChatOverride(project), one.Epic, one.Ticket.Path, one.Ticket.Identifier, string(schema.StatusLegacyAnswer), reason)
	}
	// Only a needs-rebase pause is the epic's outcome; any other pause waits on
	// a person's fix and then merges.
	if kind == string(events.NeedsRebase) {
		s.notifyEpicOutcome(project, dir, one, e, false)
	}
}

// notifyEpicOutcome sends the epic-level notice. A one-off skips it.
func (s *Merger) notifyEpicOutcome(project, dir string, one ralphloop.OneIteration, e tickets.Epic, merged bool) {
	// The epic, not one: a one-off's merge ticket is not its one-off file.
	if s.chat == nil || oneoff.IsOneOffEpic(e) {
		return
	}
	elapsed, cost := schedule.EpicTotals(e)
	counts := schedule.CountsOf(e)
	counts.Recovered = srvrecovery.RecoveredCount(dir, one.Epic)
	s.chat.EpicComplete(project, s.projects.ChatOverride(project), one.Epic, counts, elapsed, cost, merged)
}

// submitRetro files the evolve one-off for a completed loop epic or a done map.
// It runs at a loop epic's final outcome, where completed_at is stamped: the
// merge, a root pause, or all-done with auto-ff-merge off; and when a map is
// marked done. A refused submit is logged, never an error: the dedupe key
// refuses a second live retro of the same epic.
func (s *Merger) submitRetro(root queue.RootRef, projectDir string, e tickets.Epic) {
	if oneoff.IsOneOffEpic(e) || !e.EvolvedAt.IsZero() {
		return
	}
	pf, err := config.ReadProjectFile(projectDir)
	if err != nil {
		s.log.Warn("retro hook: read project file", "root", root, "err", err)
		return
	}
	mode := config.Config{Evolve: s.settings.Load().Evolve}.EvolveMode(pf)
	if mode == config.EvolveOff || mode == "" {
		return
	}
	if err := projects.EnsureOutboxProject(s.cfg.TicketStore, mode); err != nil {
		s.log.Warn("retro hook: create outbox project", "root", root, "err", err)
		return
	}
	s.idx.ProjectCache().Invalidate()
	// A maintainer's retro writes to the gx project; without one it has nowhere to go.
	if mode == config.EvolveMaintainer {
		if _, err := s.projects.Dir("gx"); err != nil {
			s.log.Warn("retro hook: maintainer mode needs a gx project, not submitting", "root", root, "err", err)
			return
		}
	}
	res, err := s.oneOffs.Submit(ticketwrite.RetroSubmit(root.Project, filepath.Base(e.Path), time.Now()))
	switch {
	case err != nil:
		s.log.Warn("retro hook: submit", "root", root, "err", err)
	case res.Refused:
		s.log.Info("retro hook: submit refused", "root", root, "reason", res.Reason, "message", res.Message)
	}
}

// StampEpic stamps each of keys with now on the epic. A failed stamp is
// logged, never fatal: the merge it records has already happened.
func (s *Merger) StampEpic(root queue.RootRef, epicPath string, keys ...string) {
	s.StampEpicRange(root, epicPath, "", "", keys...)
}

// StampEpicRange is StampEpic that also records the Epic range (the target's
// tip before and after the merge) in the same write as keys. An empty base or
// tip, or a map epic, stamps no range: a merge that happened is still
// recorded. Callers warn about a tip they could not read.
func (s *Merger) StampEpicRange(root queue.RootRef, epicPath, base, tip string, keys ...string) {
	now := time.Now().UTC()
	fields := make(map[string]any, len(keys)+2)
	for _, k := range keys {
		fields[k] = now
	}
	if base != "" && tip != "" && !tickets.IsMapEpic(epicPath) {
		fields["range_base"] = base
		fields["range_tip"] = tip
	}
	if err := epicstamp.StampEpicFields(epicPath, fields); err != nil {
		s.log.Warn("stamp epic", "root", root, "keys", keys, "err", err)
	}
	// Every merge path stamps merged_at here, so an <map>-impl merge completes its map here.
	if slices.Contains(keys, "merged_at") {
		change, err := ticketmigrate.MarkMapDone(epicPath, false)
		if err != nil {
			s.log.Warn("mark map done", "root", root, "err", err)
		}
		if change != nil {
			// A map is done only once, so its retro is submitted only once.
			s.submitRetro(root, filepath.Dir(epicPath), tickets.LoadEpicAt(filepath.Dir(change.Path)))
		}
		// A merged epic has no queue entry to clear the removed mark, so the merge does.
		if err := s.queue.ClearRemoved(root); err != nil {
			s.log.Warn("clear removed mark", "root", root, "err", err)
		}
		s.guards.GoSettle(func() { s.rec.RemoveMergedWorktree(root) })
	}
}

// mergeStyle is how an epic's merge landed, which decides where its Epic range
// comes from.
type mergeStyle int

const (
	// mergedByGx is gx's own fast-forward: the range is the target's tip before
	// the merge (the caller's before) to its tip now.
	mergedByGx mergeStyle = iota
	// mergedByHand is a merge outside gx, found in the target's reflog.
	mergedByHand
	// mergedByPR is a PR a person merged on GitHub.
	mergedByPR
)

// rangeOf is the one place that decides an epic's Epic range, for the caller to
// stamp with merged_at. The caller holds target's trunk lock. before is read
// only by mergedByGx. A map epic and any failed read give no range, logged: a
// merge that happened is still recorded, and a range is never guessed.
func rangeOf(log *slog.Logger, root queue.RootRef, e tickets.Epic, repo, target string, style mergeStyle, before string) (base, tip string) {
	if e.IsMap {
		return "", ""
	}
	switch style {
	case mergedByGx:
		if before == "" {
			return "", ""
		}
		tip, err := git.RevParse(repo, "refs/heads/"+target)
		if err != nil {
			log.Warn("read merge range, stamping no range", "root", root, "err", err)
			return "", ""
		}
		return before, tip
	case mergedByPR:
		return prRange(log, root, e, repo, target)
	}
	return reflogRange(log, root, e, repo, target)
}

// reflogRange is the Epic range of an epic merged outside gx's own fast-forward.
// No trailer commits on target is an empty range (base = tip = the target tip,
// no reflog asked). A match gives its entry's base and tip. Any other refusal
// gives no range, logged: a hand merge never gets a guessed range.
func reflogRange(log *slog.Logger, root queue.RootRef, e tickets.Epic, repo, target string) (base, tip string) {
	m, err := rlmerge.NewReflogMatcher(repo, target)
	if err != nil {
		log.Warn("read reflog, stamping no range", "root", root, "err", err)
		return "", ""
	}
	r, refusal := m.Match(e)
	switch {
	case refusal == nil:
		return r.Base, r.Tip
	case refusal.Reason == rlmerge.ReasonNoTrailerCommits:
		head, err := git.RevParse(repo, "refs/heads/"+target)
		if err != nil {
			log.Warn("read target tip, stamping no range", "root", root, "err", err)
			return "", ""
		}
		return head, head
	}
	log.Info("no reflog range for merged epic", "root", root, "reason", string(refusal.Reason))
	return "", ""
}

// stampTotals records the epic's summed tokens, cost, Codex marker and friction.
// A failed stamp is logged, never fatal, like stampEpic's.
func (s *Merger) stampTotals(root queue.RootRef, e tickets.Epic) {
	if err := epicstamp.StampEpicFields(e.Path, epicstats.SumEpic(e).Fields()); err != nil {
		s.log.Warn("stamp epic totals", "root", root, "err", err)
	}
}

// stampMergedEpic records a merged epic's line counts and totals. A failed
// count (countErr) skips the line stamps; the totals are stamped regardless.
func (s *Merger) stampMergedEpic(root queue.RootRef, e tickets.Epic, added, removed int, countErr error) {
	if countErr != nil {
		s.log.Warn("count merged lines", "root", root, "err", countErr)
	} else {
		err := epicstamp.StampEpicFields(e.Path, map[string]any{"lines_added": added, "lines_removed": removed})
		if err != nil {
			s.log.Warn("stamp epic lines", "root", root, "err", err)
		}
	}
	s.stampTotals(root, e)
}

const (
	mergeBlockKindKey   = "land_block_kind"
	mergeBlockReasonKey = "land_block_reason"
	mergeBlockFilesKey  = "land_block_files"
)

// mergePause is why a root's land paused. files is the full clashing list of a
// dirty-trunk pause; the reason text caps it.
type mergePause struct {
	reason string
	kind   events.Kind
	files  []string
}

func (s *Merger) clearMergeBlock(root queue.RootRef, epicPath string) {
	if err := epicstamp.ClearEpicFields(epicPath, mergeBlockKindKey, mergeBlockReasonKey, mergeBlockFilesKey); err != nil {
		s.log.Warn("clear merge block", "root", root, "err", err)
	}
}

// storeMergeBlock records a pause's kind, reason and files on the epic, so the
// epic's state outlives the event and a server restart.
func (s *Merger) storeMergeBlock(root queue.RootRef, epicPath string, p mergePause) {
	fields := map[string]any{mergeBlockReasonKey: p.reason, mergeBlockKindKey: string(p.kind)}
	if len(p.files) > 0 {
		fields[mergeBlockFilesKey] = p.files
	} else if err := epicstamp.ClearEpicFields(epicPath, mergeBlockFilesKey); err != nil {
		s.log.Warn("clear merge block files", "root", root, "err", err)
	}
	// A retry can change the block's kind and reason: the new one replaces the old.
	if err := epicstamp.OverwriteEpicFields(epicPath, fields); err != nil {
		s.log.Warn("store merge block", "root", root, "err", err)
	}
}

// PauseEpic stores a pause of kind on e and sends the epic's one notice, through
// the chat path notifyEpicOutcome uses. The PR flow uses it to give up on an
// epic's CI, which is no merge, so the epic-complete text would be wrong.
func (s *Merger) PauseEpic(root queue.RootRef, e tickets.Epic, kind events.Kind, reason string) {
	s.pauseEpic(root, e, mergePause{reason: reason, kind: kind})
}

func (s *Merger) pauseEpic(root queue.RootRef, e tickets.Epic, p mergePause) {
	kind, reason := p.kind, p.reason
	s.storeMergeBlock(root, e.Path, p)
	s.events.PublishEvent(wire.Event{Type: wire.EventRootPaused, Address: root.String(), Kind: string(kind), Level: wire.EventLevelWarning, Message: reason})
	if s.chat != nil && !oneoff.IsOneOffEpic(e) {
		s.chat.EpicPause(root.Project, s.projects.ChatOverride(root.Project), root.Epic, schema.PauseReason(kind).Label(), reason)
	}
}

// NothingToMerge reports whether the root's feature branch is missing or has no
// commits ahead of its target. An error reading either means there may be
// something to merge: never call an epic merged on a guess.
func (s *Merger) NothingToMerge(project string, epics []tickets.Epic, one ralphloop.OneIteration, repo string) bool {
	branch := "refs/heads/" + one.Epic
	if _, err := git.RevParse(repo, branch); err != nil {
		return errors.Is(err, git.ErrRefNotFound)
	}
	_, _, target, err := s.EpicRefs(project, epics, one.Epic, repo)
	if err != nil {
		return false
	}
	merged, err := git.IsAncestor(repo, branch, target)
	return err == nil && merged
}

// mergeRoot fast-forwards the root's target to its feature branch through the
// merge core. A non-empty reason means the root must pause, not merge; kind
// names the pause's cause. Every error pauses the
// root: one left all-done in the queue looks stuck.
func (s *Merger) mergeRoot(project string, epics []tickets.Epic, one ralphloop.OneIteration, repoDir string) mergePause {
	_, _, target, err := s.EpicRefs(project, epics, one.Epic, repoDir)
	if err != nil {
		return s.refsFailed(project, one.Epic, err)
	}
	info, err := git.IdentifyDir(repoDir)
	if err != nil {
		return mergeFailed(project, one.Epic, err)
	}
	worktrees, err := git.ListWorktrees(info.Repo)
	if err != nil {
		return mergeFailed(project, one.Epic, err)
	}
	needsRebase := fmt.Sprintf("needs rebase: %s onto %s; rebase it, then merge again", one.Epic, target)
	if err := squashEpic(info.Repo, epics, one.Epic, target, s.projects.MergeLockDir); err != nil {
		return mergeFailed(project, one.Epic, err)
	}
	out, err := s.mergeInto(info.Repo, worktrees, one.Epic, target)
	if err != nil {
		// Trunk moved outside the server between git's ff check and the ff:
		// that is a non-ff, not a failed merge.
		if ancestor, aerr := git.IsAncestor(info.Repo.Root, "refs/heads/"+target, one.Epic); aerr == nil && !ancestor {
			return mergePause{reason: needsRebase, kind: events.NeedsRebase}
		}
		// No pre-check: git decides whether local changes block the merge, and
		// only a refused merge looks at them.
		if _, dir, derr := checkoutDirFor(repoDir, target); derr == nil {
			if clashing := clashingFiles(info.Repo.Root, dir, target, one.Epic); len(clashing) > 0 {
				landed, lerr := s.landing.landOverDirtyTrunk(project, info.Repo, dir, one.Epic, target, clashing)
				if lerr != nil {
					return mergeFailed(project, one.Epic, lerr)
				}
				if landed {
					return mergePause{}
				}
				return mergePause{
					reason: fmt.Sprintf("uncommitted changes on %s (%s) clash with %s; commit or discard them, then merge again",
						target, dir, listFiles(clashing)),
					kind:  events.DirtyTrunk,
					files: clashing,
				}
			}
		}
		return mergeFailed(project, one.Epic, err)
	}
	if out.Merged {
		return mergePause{}
	}
	return mergePause{reason: needsRebase, kind: events.NeedsRebase}
}

// refsFailed is the pause for an epic whose refs can't be worked out.
func (s *Merger) refsFailed(project, epic string, err error) mergePause {
	if missing := (*ticketgit.ErrTrunkMissing)(nil); errors.As(err, &missing) {
		// Nothing merges; the project stops claiming until a person fixes trunk.
		s.rec.enterTrunkMissing(project, err.Error())
		return mergePause{reason: fmt.Sprintf("the trunk branch is missing: %v; fix the trunk, then merge again", err), kind: events.TrunkMissing}
	}
	return mergeFailed(project, epic, err)
}

func mergeFailed(project, epic string, err error) mergePause {
	return mergePause{reason: fmt.Sprintf("merge failed: %v; fix it, then merge again", err), kind: events.MergeError}
}

// clashingFiles lists the uncommitted files in the target's checkout that the
// merge would also change: files that differ between the target's tip and the
// branch's. An unrelated local change doesn't block a merge, so it isn't listed.
func clashingFiles(repoRoot, dir, target, branch string) []string {
	return clashingBetween(repoRoot, dir, "refs/heads/"+target, "refs/heads/"+branch)
}

// clashingBetween is clashingFiles for any two refs: the uncommitted files in
// dir that differ between from and to.
func clashingBetween(repoRoot, dir, from, to string) []string {
	dirty, err := git.UncommittedPaths(dir)
	if err != nil || len(dirty) == 0 {
		return nil
	}
	merged, err := git.DiffNames(repoRoot, from, to)
	if err != nil {
		return nil
	}
	touched := make(map[string]bool, len(merged))
	for _, p := range merged {
		touched[p] = true
	}
	var clashing []string
	for _, p := range dirty {
		if touched[p] {
			clashing = append(clashing, p)
		}
	}
	return clashing
}

// maxReasonFiles caps the files a dirty-trunk reason lists.
const maxReasonFiles = 5

// listFiles lists the first maxReasonFiles paths, then "+N more".
func listFiles(paths []string) string {
	list := strings.Join(paths[:min(len(paths), maxReasonFiles)], ", ")
	if extra := len(paths) - maxReasonFiles; extra > 0 {
		list += fmt.Sprintf(" +%d more", extra)
	}
	return list
}
