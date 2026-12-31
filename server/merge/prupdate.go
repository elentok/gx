package merge

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/merge/prrebase"
	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// noLockWait takes the merge lock only when it is free (or its owner is dead):
// the watcher comes back at its next tick, and a person can press again.
var noLockWait = rlmerge.RebaseLockWait{Cap: time.Nanosecond, Poll: time.Nanosecond}

// prUpdater is the Merger's handling of pull request branches.
type prUpdater struct{ *Merger }

// rebase brings the branch of e's pull request up to date with trunk and
// pushes it, under the epic's merge lock. A trunk conflict forks a merge ticket
// and returns its id. A state a person has to fix pauses the epic and returns
// the pause. With neither and no error the branch is pushed, or, when not
// manual, left alone because it is in use. An error is worth a retry and leaves
// the epic as it was.
func (s prUpdater) rebase(root queue.RootRef, repo string, e tickets.Epic, trunk string, manual bool) (string, mergePause, error) {
	var none mergePause
	lockDir, err := s.projects.MergeLockDir(e.Path)
	if err != nil {
		return "", none, err
	}
	if err := rlmerge.AcquireForRebase(lockDir, root.Epic, noLockWait); err != nil {
		return "", none, fmt.Errorf("merge lock of %s: %w", root, err)
	}
	defer func() {
		if err := rlmerge.ReleaseMergeLock(lockDir); err != nil {
			s.log.Warn("release merge lock", "root", root, "err", err)
		}
	}()
	// Read under the lock, so two passes never both fork a ticket.
	e.Tickets = tickets.LoadEpicAt(e.Path).Tickets
	if !manual && s.inUse(root, e) {
		return "", none, nil
	}
	pause := func(kind events.Kind, reason string) (string, mergePause, error) {
		s.PauseEpic(root, e, kind, reason)
		return "", mergePause{kind: kind, reason: reason}, nil
	}
	needsRebase := func(cause error) (string, mergePause, error) {
		return pause(events.NeedsRebase, fmt.Sprintf("needs rebase: %v; fix it, then retry the rebase", cause))
	}
	if err := s.EnsureFeatureWorktree(root.Project, root.Epic, repo); err != nil {
		return needsRebase(err)
	}
	point, err := startingPoint(repo, e)
	if err != nil {
		s.log.Warn("starting point", "root", root, "err", err)
	}
	dir := filepath.Join(s.projects.WorktreeDir(root.Project), root.Epic)
	before, err := git.RevParse(dir, "HEAD")
	if err != nil {
		return "", none, err
	}
	remoteTip, err := prrebase.Rebase(dir, root.Epic, trunk, point)
	var conflict *prrebase.ConflictError
	var stuck *prrebase.StuckError
	switch {
	case errors.As(err, &stuck):
		return needsRebase(stuck)
	case !errors.As(err, &conflict):
		return "", none, err
	case conflict.Foreign:
		return pause(events.PRForeignConflict, fmt.Sprintf("Someone else pushed commits to this branch that conflict with the rebase in %s. Resolve it by hand, then retry the rebase.", listFiles(conflict.Files)))
	}
	id := s.forkMergeTicket(root, repo, e, trunk, manual, &prTips{remote: remoteTip, before: before})
	if id != "" {
		return id, none, nil
	}
	if manual || mergeTicketsThisRun(e) < maxMergeTickets {
		return "", none, fmt.Errorf("fork merge ticket for %s", root)
	}
	return pause(events.NeedsRebase, fmt.Sprintf("needs rebase: the pull request of %s still conflicts with %s after %d merge tickets; rebase it, then retry the rebase", root.Epic, trunk, maxMergeTickets))
}

// inUse reports whether something else works on e's branch: a rebase onto
// trunk, a pending merge or ci-fix ticket, or an agent in the feature worktree.
func (s prUpdater) inUse(root queue.RootRef, e tickets.Epic) bool {
	feature := filepath.Join(s.projects.WorktreeDir(root.Project), root.Epic)
	return tickets.LoadEpicAt(e.Path).IsRebasing() ||
		slices.ContainsFunc(e.Tickets, func(t tickets.Ticket) bool {
			return pendingMerge(e, t) || t.Type == string(schema.TypeCIFix) && pending(t)
		}) ||
		slices.ContainsFunc(s.registry.List(), func(t runs.TrackedRun) bool {
			// No directory yet: the run is still launching.
			return worktree.DirInside(t.Cwd, feature) || t.Cwd == "" && t.Root == root.String()
		})
}

// retry is the manual merge of a pull request epic that is blocked or behind
// trunk. first is the epic's Root ticket.
func (s prUpdater) retry(m LoadedEpic, first tickets.Ticket, target string) (wire.QueueResult, error) {
	id, pause, err := s.rebase(m.Root, m.Repo, m.Epic, target, true)
	switch {
	case err != nil:
		return wire.QueueResult{}, err
	case pause.reason != "":
		return wire.QueueResult{Paused: true, PauseKind: string(pause.kind), Message: pause.reason}, nil
	}
	s.clearMergeBlock(m.Root, m.Epic.Path)
	if id == "" {
		// The entry also retires an older ticket's foreign-conflict outcome.
		if err := prflow.Append(m.Epic.Path, prflow.Entry{Kind: prflow.KindRebaseRetried}); err != nil {
			return wire.QueueResult{}, err
		}
		return wire.QueueResult{Rebased: true}, nil
	}
	if err := s.ensureRootQueued(m.Root, first); err != nil {
		return wire.QueueResult{}, err
	}
	return wire.QueueResult{MergeTicket: tickets.Address{Project: m.Root.Project, Epic: m.Root.Epic, ID: id}.String()}, nil
}

// prTips are the commits a PR merge ticket records for the push that follows
// it: remote is origin's tip of the branch, to lease on, and before is the
// branch's tip before gx rebased it, to restore when the push is rejected.
type prTips struct{ remote, before string }

var prTipLines = regexp.MustCompile(`(?m)^Remote tip: ([0-9a-f]{40,64})\nBranch tip before: ([0-9a-f]{40,64})$`)

// ParsePRTips reads the tips a PR merge ticket's body records; ok is false when
// it records none.
func ParsePRTips(body string) (remoteTip, restoreTo string, ok bool) {
	m := prTipLines.FindStringSubmatch(body)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// prMergeBody is the body of a PR-mode merge ticket, for a trunk conflict of
// the pull request. point is the starting point of a stacked epic, else "".
func prMergeBody(id, epic, trunk, point string, tips prTips) string {
	target := "origin/" + trunk
	body := fmt.Sprintf(`
# %[1]s — Merge %[2]s onto %[3]s

## What to build

The pull request of %[2]s conflicts with %[4]s. gx already brought the branch up to date with origin/%[2]s.

Rebase it onto %[3]s and resolve the conflicts. Nothing merges locally.

Never push: gx pushes the branch. If you cannot resolve a conflict, do not ask: run `+"`git rebase --abort`"+` and report finished. gx will pause the epic.

Remote tip: %[5]s
Branch tip before: %[6]s
`, id, epic, target, trunk, tips.remote, tips.before)
	if point != "" {
		body += startingPointNote(target, point)
	}
	return body
}
