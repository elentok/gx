package supervise

import (
	"errors"
	"fmt"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/deps"
)

// smartZoneRecovery holds the smart-zone-breach sub-state that WaitForFinish's
// main loop carries across poll ticks: whether the just-completed recovery's
// own side effects should be absorbed rather than mistaken for an
// operator-raised block (see consumeJustRecovered), and the gated-give-up
// bookkeeping a breach's recovery can leave behind for a later "finished" poll
// to resolve (see pendingUnresolved). Keeping this behind one type gives the
// main loop a narrow interface — checkAndRecover, consumeJustRecovered,
// pendingUnresolved, recordGatedGiveUp — instead of three loop-local variables
// threaded through every branch.
type smartZoneRecovery struct {
	zone int

	// justRecovered guards the poll tick immediately after checkAndRecover's
	// recoverSmartZoneBreach call: its own ctrl+c-interrupt-and-compact
	// sequence can leave the pane reporting "blocked" as a side effect (a
	// confirmation dialog it didn't fully clear, an unconfirmed compact) that
	// looks identical to an operator-raised prompt. It only ever covers the
	// one immediately-following tick, not the recovery call itself — the
	// recovery call runs synchronously, so there is no poll tick during it to
	// guard.
	justRecovered bool

	// gatedGiveUps counts consecutive recoveries that ended in a gated
	// give-up (see errCompactNeverConfirmed) within this call to WaitForFinish.
	gatedGiveUps int

	// pending is the compaction-boundary snapshot taken just before the
	// "/compact" of the most recent gated give-up, kept alive until some later
	// read proves a boundary merged. While it is unresolved the pane's own
	// "finished" report proves nothing: the shape that produces a gated
	// give-up in the first place is a pane reporting idle throughout a
	// running compaction, and that same pane answers the ordinary finish poll
	// idle too.
	pending *compactBoundarySnapshot
}

func newSmartZoneRecovery(zone int) *smartZoneRecovery {
	return &smartZoneRecovery{zone: zone}
}

// consumeJustRecovered reports whether the tick right after a recovery is
// still pending, clearing the flag so only that one tick is guarded.
func (r *smartZoneRecovery) consumeJustRecovered() bool {
	if !r.justRecovered {
		return false
	}
	r.justRecovered = false
	return true
}

// pendingUnresolved reports whether a prior gated give-up's compaction still
// has nothing in the transcript to show for it, i.e. a "finished" poll result
// right now would be that same uncorroborated claim rather than a real finish.
func (r *smartZoneRecovery) pendingUnresolved(d deps.Deps, p LaunchParams, sessionID string) bool {
	return r.pending != nil && r.pending.unresolved(d, p, sessionID)
}

// recordGatedGiveUp counts another consecutive gated give-up and reports
// whether that reaches maxConsecutiveGatedGiveUps, at which point the caller
// must stop retrying and escalate.
func (r *smartZoneRecovery) recordGatedGiveUp() (exceeded bool) {
	r.gatedGiveUps++
	return r.gatedGiveUps >= maxConsecutiveGatedGiveUps
}

type interruptResult int

const (
	// interruptIdle: the agent stopped and takes a prompt now.
	interruptIdle interruptResult = iota
	// interruptPending: the key went out but the agent is not idle yet.
	interruptPending
	// interruptRefused: no key went out.
	interruptRefused
)

// interrupt sends one interrupt and logs it when the agent did not end up idle.
// An error means the interrupt failed for a reason waiting won't fix.
func interrupt(d deps.Deps, p LaunchParams, sessionID, why string) (interruptResult, error) {
	err := d.Runner.Interrupt(p.SessionOrDefault())
	var result interruptResult
	var note string
	switch {
	case err == nil:
		return interruptIdle, nil
	// Checked first: it wraps ErrNotReady.
	case errors.Is(err, agentrunner.ErrInterruptSent):
		result, note = interruptPending, "interrupt key sent to %s after %s; waiting for idle without sending it again"
	case errors.Is(err, agentrunner.ErrNotReady):
		result, note = interruptRefused, "%s refused the interrupt after %s; retrying"
	default:
		return interruptRefused, fmt.Errorf("interrupting %s after %s: %w", p.Label, why, err)
	}
	return result, p.LogAgentEvent(string(events.InterruptPending), sessionID, fmt.Sprintf(note, p.Label, why))
}

// interruptOrRetry interrupts the pane ahead of a recovery. retry reports a
// refusal: the caller skips this poll and tries again on the next one. After a
// sent key it blocks until the agent settles, so no later poll sends it again.
func interruptOrRetry(d deps.Deps, p LaunchParams, sessionID, why string) (retry bool, err error) {
	result, err := interrupt(d, p, sessionID, why)
	if err != nil || result != interruptPending {
		return result == interruptRefused, err
	}
	for waitedMs := 0; ; {
		_, err := d.Runner.Wait(p.SessionOrDefault(), waitForFinishStates, SmartZonePollMs*time.Millisecond)
		if err == nil {
			return false, nil
		}
		waitedMs += SmartZonePollMs
		if !errors.Is(err, agentrunner.ErrTimeout) || (p.FinishTimeoutMs > 0 && waitedMs >= p.FinishTimeoutMs) {
			return false, fmt.Errorf("waiting for %s to go idle after the %s interrupt: %w", p.Label, why, err)
		}
	}
}

// checkAndRecover reads the session's current context occupancy and, on a
// breach, interrupts the pane and runs recoverSmartZoneBreach, updating the
// gated-give-up bookkeeping from its outcome. breached reports whether a
// breach was found at all (whether or not recovery itself succeeded) — the
// caller resets its own elapsed-poll-time counter only when breached is true.
// A non-nil err means the caller must abort WaitForFinish entirely, same as
// every other hard failure in the main loop.
func (r *smartZoneRecovery) checkAndRecover(d deps.Deps, p LaunchParams, sessionID string) (breached bool, err error) {
	occupancy, found, decidable, occErr := smartZoneOccupancy(d, p.Agent, p.SessionCwd, sessionID)
	if occErr == nil && found {
		p.EventSink().ContextOccupancy(p.Ticket, occupancy)
	}
	if occErr != nil || !decidable || occupancy <= r.zone {
		return false, nil
	}

	if retry, err := interruptOrRetry(d, p, sessionID, "smart-zone breach"); retry || err != nil {
		return false, err
	}
	reason := fmt.Sprintf("context occupancy %d exceeds --smart-zone %d", occupancy, r.zone)
	// Snapshotted here rather than read back out of recoverSmartZoneBreach:
	// the gate's predicate is "count greater than the count at submission
	// time", so the snapshot only means anything if it is taken before
	// "/compact" goes out.
	baseline := readCompactBoundaries(d, p.Agent, p.SessionCwd, sessionID)
	recovered, recErr := recoverSmartZoneBreach(d, p, sessionID, reason, r.zone)
	switch {
	case errors.Is(recErr, errCompactNeverConfirmed):
		// A gated give-up (the pane claimed completion the transcript never
		// corroborated) is a failed recovery, not a failed iteration: the agent
		// is still alive and may well compact on its own, so keep polling and
		// let the next breach try again. Every other error still aborts.
		r.pending = &baseline
		if r.recordGatedGiveUp() {
			return true, gatedGiveUpsExhausted(p.Label, r.gatedGiveUps, recErr)
		}
	case recErr != nil:
		return true, recErr
	case recovered:
		// Only the bool says a recovery actually completed. The non-gated
		// failure branch returns (false, nil), reporting itself through the
		// sink instead of the error, so resetting on a nil error would clear
		// the counter for precisely the failures that prove nothing about
		// whether compaction is progressing.
		r.gatedGiveUps = 0
		r.pending = nil
	}
	r.justRecovered = true
	return true, nil
}
