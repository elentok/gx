package runs

import (
	"errors"
	"slices"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/ralphloop/ticketops"
	"github.com/elentok/gx/server/sched/rebasenote"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// RebaseStop is the stop for a rebase. The ticket is not paused: it goes back
// to open with its session saved, and the frontier claims it again after the
// rebase.
var RebaseStop = Stop{Reason: "epic rebase", CloseReason: ticketops.CloseRelaunch, Release: true}

// ErrCherryPickInProgress refuses a feature-branch WIP commit mid-cherry-pick.
var ErrCherryPickInProgress = errors.New("a cherry-pick is in progress on the feature worktree")

// ErrLockNotHeld refuses a feature-branch WIP commit without land.lock.
var ErrLockNotHeld = errors.New("land.lock is not held")

// StopForRebase stops t's session for a rebase and reopens its ticket, the
// same way whoever settles the run first.
func (s *Stopper) StopForRebase(t TrackedRun) error {
	s.Registry.MarkStop(t.Address, RebaseStop)
	if addr, err := tickets.ParseAddress(t.Address, tickets.AddressContext{}); err == nil {
		if dir, err := s.ProjectDir(addr.Project); err == nil {
			if err := rebasenote.WriteStopped(dir, addr); err != nil {
				return err
			}
		}
	}
	_, err := s.SettleStop(t)
	return err
}

// recordSession saves the live native session id once, so the later resume has
// it. Best-effort, as ralphloop/supervise.RecordLiveSession is.
func recordSession(r agentrunner.Runner, t TrackedRun) {
	id := t.Session.SessionID
	if st, err := r.Status(t.Session); err == nil && st.SessionID != "" {
		id = st.SessionID
	}
	if id == "" {
		return
	}
	if tk, err := schema.ParseTicket(t.TicketPath); err == nil && !slices.Contains(tk.SessionIDs, id) {
		_ = ticketops.AppendSessionID(t.TicketPath, id)
	}
}

// releaseClaim reopens the ticket and keeps its session ids.
func releaseClaim(ticketPath string) error {
	return ticketops.UpdateTicket(ticketPath, func(t *schema.Ticket) {
		t.Status = schema.StatusOpen
		t.IterationStatus = ""
	})
}

// WipTicketBranch saves the edits of a ticket branch in a WIP commit (empty
// when clean). It runs before the lock wait, as ticket worktrees are not shared
// with a merge, and for a paused ticket too: it changes no status.
func WipTicketBranch(dir string) error { return history.MakeWipCommit(dir) }

// WipFeatureBranch saves the edits of the feature worktree in a WIP commit.
// The rebase calls it once it holds land.lock; it refuses while a cherry-pick
// is in progress there.
func WipFeatureBranch(dir string, lockHeld bool) error {
	if !lockHeld {
		return ErrLockNotHeld
	}
	busy, err := history.CherryPickInProgress(dir)
	if err != nil {
		return err
	}
	if busy {
		return ErrCherryPickInProgress
	}
	return history.MakeWipCommit(dir)
}
