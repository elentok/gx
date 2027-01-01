package supervise

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/tickets/forkprogress"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/transcript"
)

// VerifyCapMargin is how far below the smart zone a verify session is
// interrupted, leaving room for it to write its results.
const VerifyCapMargin = agent.SmartZoneCeiling - agent.VerifyInterrupt

// ForkGuardMargin is how far below the smart zone an implement session is
// interrupted, leaving room for it to commit and fork.
const ForkGuardMargin = agent.SmartZoneCeiling - agent.ImplementInterrupt

// ContextCapPollMs is the poll interval while a cap can still fire. One
// SmartZonePollMs poll is long enough for a session to run far past the limit.
const ContextCapPollMs = 4_000

// maxCapPromptSends is how many idle polls may fail to deliver the wrap-up
// prompt before the wait gives up.
const maxCapPromptSends = 3

// overrunNote ends both cap-stop prompts. It is conditional because a cap stop
// does not always mean the work passed 2x its budget. It holds no % verb: the
// prompts are Sprintf formats with one %d.
const overrunNote = "If the work is above 2x `expected_context_window`, write ONE `gx tickets summary add` call that includes " +
	"`--overrun '<what cost the extra tokens>'` along with the other summary flags, and do not add a second entry for the overrun."

// automatedStopNote opens every prompt that follows an interrupt. Without it
// agents read the interrupt as a person rejecting their work.
const automatedStopNote = "This is an automated message from gx, and no person sent it. " +
	"Any \"user rejected\" or \"interrupted by user\" notice you saw came from this stop. " +
	"A command this stop interrupted may have taken effect even if it reads as rejected, " +
	"so check its result before you report it or run it again. " +
	"A rejected edit or write may already be applied: run `git status` and `git diff` before you decide what is built. " +
	"A subagent that was running when this stop landed was stopped too and cannot be resumed: do not try. " +
	"This automated message authorises a fresh subagent, whatever the resume error says about the user asking. " +
	"Check what the stopped subagent had finished, and start a fresh subagent only for the part still undone, with a prompt that names it. " +
	"Never do its work in your own context: if a fresh subagent does not fit in what is left, fork that work into a child ticket (implement) or follow the cap-stop step of the verify skill (verify), then finish. " +
	"Continue with the instructions that follow. "

// ContextCapState is the "cap already fired" state shared by every wait of one
// iteration, so a later wait (the corrective retry) does not stop the session a
// second time. A resume starts with a fresh one, so ContextCap.Tick also reads
// the run log: the cap interrupts one agent session at most once.
type ContextCapState struct {
	Fired bool
	// session is the agent session Fired and owed are about.
	session string
	// owed: the session was interrupted and has not got the wrap-up prompt.
	owed        bool
	failedSends int
	// deferredSince is when a live background task first held the stop back, or
	// zero while nothing does.
	deferredSince time.Time
	// deferredTask is the task deferredSince belongs to. No tick runs while an
	// ended turn is held, so one task can give way to another unobserved.
	deferredTask string
}

// ContextCap interrupts a verify or implement session once, when its context
// occupancy first passes the smart zone minus VerifyCapMargin (verify) or
// ForkGuardMargin (implement). It sends a wrap-up prompt and never compacts.
// The stop waits while a background task is live and the agent is not in a
// running turn: interrupting a session that is idle and waiting on a task can
// end with the agent quitting. An agent in a running turn is stopped even with a
// task live.
type ContextCap struct {
	limit int
	event events.Type
	name  string
	// prompt has one %d verb, for the limit.
	prompt string
	state  *ContextCapState
}

// NewContextCap returns nil when p's pane gets no cap: a pane the launch did not
// opt in by giving it a state (only the main iteration launch does; the
// conflict-resolution pane shares the ticket's params but is not that session),
// a ticket that is neither verify nor implement, or a smart zone no larger than
// the ticket's margin (VerifyCapMargin or ForkGuardMargin).
func NewContextCap(p LaunchParams, smartZone int) *ContextCap {
	if p.ContextCap == nil {
		return nil
	}
	c := &ContextCap{state: p.ContextCap}
	var margin int
	switch {
	case p.TicketData.IsVerify():
		margin = VerifyCapMargin
		c.event, c.name = events.VerifyCapStopped, "verify cap"
		c.prompt = automatedStopNote + "gx stopped you because you exceeded %d tokens in the context window, the verify token cap. " +
			"Follow the cap-stop step in the `" + agent.VerifySkill + "` skill for your role (part, collect or lone) and finish up now. " + overrunNote
	case IsImplementTicket(p):
		margin = ForkGuardMargin
		c.event, c.name = events.ForkGuardFired, "fork guard"
		c.prompt = automatedStopNote + "gx stopped you because you passed %d tokens in the context window. Do not compact. " +
			"First restore any temporary break you made in product code for a red run, with a file edit. Then commit what passes. If only finishing steps, or named edits of about 10K of work or less, are left, " +
			"finish them in this session. Before a second follow-on in a row that checked none of its inherited mock states, run `" +
			forkprogress.HandToReviewCommand("<ticket>") + "` first. Otherwise fork the rest into child tickets, as in \"Forking when the ticket outgrows budget\" " +
			"in the `gx-implement` skill, then finish. A red part too big to finish is reverted, and its diff goes into the child ticket as a patch, as that skill describes. " +
			"`gx check` is still allowed and required: if this stop rejected a running `gx check`, run it again and then finish. " +
			"Skip `gx check` only when the ticket has no commit of its own and `git status` is clean. " + overrunNote
	default:
		return nil
	}
	if smartZone <= margin {
		return nil
	}
	c.limit = smartZone - margin
	return c
}

// Tick, the first time the occupancy of the session sessionID passes the cap,
// interrupts the pane and sends the wrap-up prompt, or leaves it owed to
// Deliver while the agent is not idle yet. A session the run log shows as
// already stopped is left alone. While a background task is live the stop is
// deferred, and a task that outlasts the hold cap pauses the ticket with a
// *BlockedPausedError. stopped reports whether it did interrupt, so the caller
// can reset its elapsed-poll-time counter. A nil receiver never stops anything.
func (c *ContextCap) Tick(d deps.Deps, p LaunchParams, sessionID string) (stopped bool, err error) {
	c.follow(sessionID)
	if c == nil || c.state.Fired {
		return false, nil
	}
	occupancy, _, decidable, occErr := smartZoneOccupancy(d, p.Agent, p.SessionCwd, sessionID)
	if occErr != nil || !decidable {
		return false, nil
	}
	if occupancy <= c.limit {
		c.state.deferredSince = time.Time{}
		return false, nil
	}
	fired, err := c.firedBefore(p, sessionID)
	if err != nil {
		return false, err
	}
	if fired {
		c.state.Fired = true
		return false, nil
	}
	if deferred, err := c.deferForTask(d, p, sessionID, occupancy); err != nil || deferred {
		return false, err
	}
	if reportedFinished(p) {
		return false, nil
	}
	result, err := interrupt(d, p, sessionID, c.name)
	if err != nil || result == interruptRefused {
		return false, err
	}
	c.state.Fired, c.state.owed = true, true

	reason := fmt.Sprintf("context occupancy %d exceeds the %s %d", occupancy, c.name, c.limit)
	ev := p.AgentEvent(string(c.event), sessionID, reason)
	ev.PromptOwed = true
	if err := runlog.AppendEvent(p.ScratchDir, p.EpicName, ev); err != nil {
		return true, err
	}
	if c.event == events.VerifyCapStopped {
		p.EventSink().VerifyCapStopped(p.Ticket)
	}

	if result == interruptIdle {
		_, err = c.Deliver(d, p, sessionID)
	}
	return true, err
}

// follow drops what the state holds about an earlier session: a held resume that
// started fresh runs one the cap has not stopped. An unknown sessionID changes
// nothing.
func (c *ContextCap) follow(sessionID string) {
	if c == nil || sessionID == "" {
		return
	}
	if c.state.session != "" && c.state.session != sessionID {
		*c.state = ContextCapState{}
	}
	c.state.session = sessionID
}

// deferForTask reports whether a live background task holds the stop back. A
// session in a running turn (working, Background false) is not waiting on the
// task, so it is stopped. A blocked session or a failed status read defers. At
// the hold cap it pauses the ticket and returns the pause as err.
func (c *ContextCap) deferForTask(d deps.Deps, p LaunchParams, sessionID string, occupancy int) (bool, error) {
	task, live, _ := readLiveTask(d, p, sessionID)
	if !live || turnRunning(d, p, sessionID) {
		c.state.deferredSince = time.Time{}
		return false, nil
	}
	now := clockNow(d)
	if c.state.deferredSince.IsZero() || task.TaskID != c.state.deferredTask {
		c.state.deferredSince, c.state.deferredTask = now, task.TaskID
		reason := fmt.Sprintf("context occupancy %d exceeds the %s %d", occupancy, c.name, c.limit)
		if err := p.LogGateEvent(events.CapDeferred, sessionID, task.TaskID, reason); err != nil {
			return true, err
		}
	}
	if now.Sub(c.state.deferredSince) < holdCap() {
		return true, nil
	}
	var tasks []transcript.BackgroundTaskMarker
	if task.TaskID != "" {
		tasks = append(tasks, task)
	}
	return true, pauseBackgroundTaskHold(p, sessionID, tasks, nil)
}

// reportedFinished reads the ticket fresh (the launch copy is from claim time)
// and reports whether it says finished: a session with nothing left to do needs
// no stop. An unreadable ticket or an empty path counts as not finished.
func reportedFinished(p LaunchParams) bool {
	if p.TicketPath == "" {
		return false
	}
	t, err := schema.ParseTicket(p.TicketPath)
	return err == nil && t.IterationStatus == schema.IterationStatusFinished
}

// turnRunning reports whether the runner shows a running turn. Codex reports a
// background terminal as working with Background true, so the state alone is no
// test. Claude seems to report busy while only a sub-agent runs, so its
// transcript showing an ended turn overrides the status.
func turnRunning(d deps.Deps, p LaunchParams, sessionID string) bool {
	if d.Runner == nil {
		return false
	}
	st, err := d.Runner.Status(p.SessionOrDefault())
	if err != nil || st.State != agentrunner.StateWorking || st.Background {
		return false
	}
	if p.Agent != agent.AgentClaude || d.ReadTurnEnded == nil {
		return true
	}
	ended, err := d.ReadTurnEnded(p.SessionCwd, sessionID)
	return err != nil || !ended
}

// deferring reports whether a live background task is holding the stop back.
func (c *ContextCap) deferring() bool { return c != nil && !c.state.deferredSince.IsZero() }

// firedBefore reports whether an earlier wait stopped sessionID and the session
// got the wrap-up prompt. A stop still owing it does not count: the session was
// never told what to do.
func (c *ContextCap) firedBefore(p LaunchParams, sessionID string) (bool, error) {
	evs, _, err := runlog.ReadEvents(p.ScratchDir, p.EpicName)
	if err != nil {
		return false, fmt.Errorf("reading the run log for an earlier %s stop: %w", c.name, err)
	}
	return slices.ContainsFunc(evs, func(ev runlog.Event) bool {
		if ev.Ticket != p.Ticket || ev.AgentSession != sessionID {
			return false
		}
		return ev.Type == string(events.CapPromptDelivered) || ev.Type == string(c.event) && !ev.PromptOwed
	}), nil
}

// PollInterval is how long a wait loop's next poll may take, given the interval
// normal it uses with no cap to watch. A nil or fired cap keeps normal.
func (c *ContextCap) PollInterval(normal time.Duration) time.Duration {
	if c == nil || c.state.Fired {
		return normal
	}
	return min(normal, ContextCapPollMs*time.Millisecond)
}

// owes reports whether the wrap-up prompt is still to be delivered.
func (c *ContextCap) owes() bool { return c != nil && c.state.owed }

// Deliver sends an owed wrap-up prompt to a session the caller found idle. held
// reports that one was owed, so the session has not finished yet. An error means
// the prompt can never be delivered. A nil receiver owes nothing.
func (c *ContextCap) Deliver(d deps.Deps, p LaunchParams, sessionID string) (held bool, err error) {
	c.follow(sessionID)
	if !c.owes() {
		return false, nil
	}
	if reportedFinished(p) {
		c.state.owed = false
		return false, nil
	}
	sendErr := d.Runner.Prompt(p.SessionOrDefault(), fmt.Sprintf(c.prompt, c.limit))
	if sendErr == nil {
		c.state.owed = false
		return true, p.LogAgentEvent(string(events.CapPromptDelivered), sessionID, "")
	}
	err = fmt.Errorf("sending the %s prompt to %s: %w", c.name, p.Label, sendErr)
	if !errors.Is(sendErr, agentrunner.ErrNotDelivered) && !errors.Is(sendErr, agentrunner.ErrNotReady) {
		return true, err
	}
	if c.state.failedSends++; c.state.failedSends >= maxCapPromptSends {
		return true, err
	}
	return true, p.LogAgentEvent(string(events.InterruptPending), sessionID, err.Error())
}
