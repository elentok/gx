package ralphloop

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/supervise"
	"github.com/elentok/gx/ralphloop/ticketops"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// errClaimReleased ends finishIteration for a ticket that went back to open on
// the agent's block report: neither merged nor paused.
var errClaimReleased = errors.New("claim released")

// adoptBlockReport honours an agent's `iteration_status: blocked` report (`gx
// tickets block`) before commits are counted. handled is false with no report.
// A released claim returns errClaimReleased. An iteration that holds work, as
// when the agent carried on after reporting, pauses and keeps everything.
func adoptBlockReport(d deps.Deps, p iterationParams, path, pane, base, branch, sessionID string) (handled bool, err error) {
	current, err := schema.ParseTicket(p.Ticket.Path)
	if err != nil {
		return false, fmt.Errorf("reading ticket %s for block adoption: %w", p.Ticket.Path, err)
	}
	if current.IterationStatus != schema.IterationStatusBlocked {
		return false, nil
	}
	built, err := builtWork(d, path, base, branch)
	if err != nil {
		return false, fmt.Errorf("checking blocked iteration %s: %w", p.Ticket.Identifier, err)
	}
	if built == "" {
		if err := releaseClaim(d, p, path, pane, branch, sessionID); err != nil {
			return false, fmt.Errorf("releasing blocked ticket %s: %w", p.Ticket.Identifier, err)
		}
		return true, errClaimReleased
	}
	_, err = ticketops.PauseTicket(p.Sink, ticketops.PauseRequest{
		ScratchDir: p.ScratchDir, EpicName: p.FeatureBranch, Ticket: p.Ticket.Identifier, Path: p.Ticket.Path,
		Type: events.Paused, Kind: events.IterationError,
		Reason: "agent reported blocked, but the iteration holds work, so nothing was removed\n" + built,
		Repair: schema.FaultState{Label: worktree.IterationLabel(p.FeatureBranch, p.Ticket.Identifier), Branch: branch, Worktree: path},
		Event:  p.agentEvent(pane, sessionID, path),
	})
	if err != nil {
		return false, fmt.Errorf("pausing blocked ticket: %w", err)
	}
	return true, nil
}

// builtWork names the commits and uncommitted files a release would lose; ""
// when there are none.
func builtWork(d deps.Deps, path, base, branch string) (string, error) {
	var found []string
	ahead, err := iterationCommitsAhead(d, path, base, branch)
	if err != nil {
		return "", fmt.Errorf("counting commits ahead of %s: %w", base, err)
	}
	if ahead > 0 {
		subjects, err := d.CommitSubjects(path, base, branch)
		if err != nil {
			return "", fmt.Errorf("reading commit subjects: %w", err)
		}
		found = append(found, fmt.Sprintf("commits (%d): %s", ahead, strings.Join(subjects, "; ")))
	}
	if d.UncommittedChanges != nil {
		dirty, err := d.UncommittedChanges(path)
		if err != nil {
			return "", fmt.Errorf("reading uncommitted changes: %w", err)
		}
		if len(dirty) > 0 {
			files := make([]string, len(dirty))
			for i, c := range dirty {
				files[i] = c.Path
			}
			found = append(found, "uncommitted files: "+strings.Join(files, ", "))
		}
	}
	return strings.Join(found, "\n"), nil
}

// ReleaseBlockedClaim releases a block report whose agent can no longer be
// finished (a restart found its runner or agent gone) and whose iteration the
// caller found empty.
func ReleaseBlockedClaim(d deps.Deps, o OneIteration, w IterationWorktree) error {
	p := iterationParams{
		RepoDir: o.RepoDir, FeatureWorktree: w.featureWorktree, FeatureBranch: o.Epic,
		Agent: o.Agent, Ticket: o.Ticket, ScratchDir: o.ScratchDir,
	}
	return releaseClaim(d, p, w.Path, "", w.Branch, "")
}

// releaseClaim adds the blocker to blocked_by, removes the iteration and
// reopens the ticket, so its next claim starts from a tip holding the
// blocker's work. The reopen comes last: until then the report is still on the
// ticket and a restart settles it again.
func releaseClaim(d deps.Deps, p iterationParams, path, pane, branch, sessionID string) error {
	blocker, err := reportedBlocker(p.Ticket.Path)
	if err != nil {
		return err
	}
	err = schema.UpdateTicket(p.Ticket.Path, func(t *schema.Ticket) {
		if !slices.ContainsFunc(t.BlockedBy, func(id schema.TicketID) bool { return tickets.PadID(string(id)) == blocker.ID }) {
			t.BlockedBy = append(t.BlockedBy, schema.TicketID(blocker.ID))
		}
	})
	if err != nil {
		return fmt.Errorf("adding blocker %s: %w", blocker, err)
	}
	// Stopped before the removal, so nothing writes into the worktree meanwhile.
	if err := stopSession(d, p, pane); err != nil {
		return err
	}
	if err := finishCleanup(d, p.RepoDir, p.FeatureWorktree, path, branch, agentrunner.Session{}, true); err != nil {
		return err
	}
	reason := "blocked by " + blocker.String()
	if err := ticketlog.StartOver(p.Ticket.Path, supervise.ClockOf(d), "claim released: "+reason, ""); err != nil {
		return fmt.Errorf("reopening ticket: %w", err)
	}
	p.logTicketEventReason(string(events.ClaimReleased), pane, sessionID, path, reason)
	return nil
}

// reportedBlocker is the blocker of the ticket's latest block report.
func reportedBlocker(ticketPath string) (tickets.Address, error) {
	evs, err := ticketlog.ReadLog(ticketPath)
	if err != nil {
		return tickets.Address{}, fmt.Errorf("reading ticket log: %w", err)
	}
	for _, e := range slices.Backward(evs) {
		if e.Type == ticketlog.EventIterationBlocked {
			return tickets.ParseAddress(e.Blocker, tickets.AddressContext{})
		}
	}
	return tickets.Address{}, errors.New("iteration_status is blocked but the ticket log has no block report")
}
