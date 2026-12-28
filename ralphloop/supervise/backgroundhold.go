package supervise

import (
	"fmt"
	"os"
	"time"

	"github.com/elentok/gx/backgroundtask"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/ticketops"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/transcript"
)

// BackgroundTaskLive re-reads, from state only, whether a background task is
// live right now: the same reading WaitForBackgroundTasks holds on, for callers
// about to act on a finish (the stall nudge, the zero-commit pause). A Codex
// session is live while its title heuristic reports Background.
func BackgroundTaskLive(d deps.Deps, p LaunchParams, sessionID string) bool {
	_, live, awaitingTurnEnd := readLiveTask(d, p, sessionID)
	return live || awaitingTurnEnd
}

// readLiveTask reports whether a task itself is live, and which (Codex names
// none, so its marker is empty). awaitingTurnEnd is a turn a task woke, which
// is not a live task.
func readLiveTask(d deps.Deps, p LaunchParams, sessionID string) (task transcript.BackgroundTaskMarker, live, awaitingTurnEnd bool) {
	if p.Agent == agent.AgentCodex {
		if d.Runner == nil {
			return task, false, false
		}
		st, err := d.Runner.Status(p.SessionOrDefault())
		return task, err == nil && st.Background, false
	}
	if p.Agent != agent.AgentClaude || d.ReadBackgroundTasks == nil || sessionID == "" {
		return task, false, false
	}
	tr, err := d.ReadBackgroundTasks(p.SessionCwd, sessionID)
	if err != nil {
		return task, false, false
	}
	reading := backgroundtask.Resolve(backgroundtask.PidUnknown, tr, nil)
	reportedAt := reportCutoff(p, reading)
	processDead := func(id string) bool {
		if d.ReadBackgroundProcess == nil {
			return false
		}
		proc, err := d.ReadBackgroundProcess(sessionID, id)
		return err == nil && proc.Known && !proc.Alive
	}
	for _, m := range reading.Tasks {
		if classifyTask(m, reportedAt, processDead) == taskLive {
			return m, true, reading.AwaitingTurnEnd
		}
	}
	return task, false, reading.AwaitingTurnEnd
}

type taskClass int

const (
	// taskOther is any task with a status no gate acts on.
	taskOther taskClass = iota
	// taskResolved is a task that finished.
	taskResolved
	// taskAgedOut is an outstanding task too old to wait on.
	taskAgedOut
	// taskGone is a fresh task whose process is known to be gone.
	taskGone
	// taskIgnored is a fresh task that started before the finished report.
	taskIgnored
	// taskLive is a fresh task a finish must wait on.
	taskLive
)

// classifyTask is the one test of whether a task keeps a finish waiting, shared
// by the gate wait and BackgroundTaskLive so the two cannot drift. gone says
// whether a task's process is known dead; reportedAt is zero when no finished
// report applies.
func classifyTask(m transcript.BackgroundTaskMarker, cut reportCut, gone func(id string) bool) taskClass {
	switch m.Status {
	case transcript.BackgroundTaskOutstandingFresh:
	case transcript.BackgroundTaskResolved:
		return taskResolved
	case transcript.BackgroundTaskOutstandingAgedOut:
		return taskAgedOut
	default:
		return taskOther
	}
	if gone(m.TaskID) {
		return taskGone
	}
	if cut.asked || (!cut.finishedAt.IsZero() && m.StartedAt.Before(cut.finishedAt)) {
		return taskIgnored
	}
	return taskLive
}

// reportCut says which tasks an agent report lets a finish skip. finishedAt is
// the time of a finished report: only tasks started before it are skipped.
// asked is an open question: every task is skipped, since the question must
// reach the person whatever a task does.
type reportCut struct {
	finishedAt time.Time
	asked      bool
}

// reportCutoff is the report that ends a hold. A report with an ended turn
// settles the agent, but a turn still running (AwaitingTurnEnd) voids it.
func reportCutoff(p LaunchParams, reading backgroundtask.Reading) reportCut {
	if reading.AwaitingTurnEnd {
		return reportCut{}
	}
	return agentReportCut(p)
}

// holdState owns the sets one background-task gate wait tracks: the tasks it is
// holding on, the ones it ignores because they predate the finished report, and
// the ones whose process vanished.
type holdState struct {
	held, ignored, gone map[string]bool
}

func newHoldState() *holdState {
	return &holdState{held: map[string]bool{}, ignored: map[string]bool{}, gone: map[string]bool{}}
}

// hold marks id held and reports whether it is newly held.
func (s *holdState) hold(id string) bool {
	if s.held[id] {
		return false
	}
	s.held[id] = true
	return true
}

// release drops id from the held set and reports whether it was held.
func (s *holdState) release(id string) bool {
	was := s.held[id]
	delete(s.held, id)
	return was
}

// releaseAll empties the held set and returns the ids it held.
func (s *holdState) releaseAll() []string {
	ids := make([]string, 0, len(s.held))
	for id := range s.held {
		ids = append(ids, id)
	}
	clear(s.held)
	return ids
}

// ignore drops id from the held set, marks it ignored and reports whether that
// is new.
func (s *holdState) ignore(id string) bool {
	delete(s.held, id)
	if s.ignored[id] {
		return false
	}
	s.ignored[id] = true
	return true
}

// markGone moves id from held to gone.
func (s *holdState) markGone(id string) {
	delete(s.held, id)
	s.gone[id] = true
}

func (s *holdState) isGone(id string) bool { return s.gone[id] }

// BackgroundTaskHoldCap is the one cap on every live-task hold: a task, or a
// turn a task woke, that outlasts it pauses the ticket instead of waiting on.
const BackgroundTaskHoldCap = 120 * time.Minute

// BackgroundTaskHoldCapEnv replaces the cap with a Go duration: the fixture's
// knob, since two hours is out of reach of a browser flow.
const BackgroundTaskHoldCapEnv = "GX_BACKGROUND_TASK_HOLD_CAP"

// holdCap is the cap in force: the env's duration when it parses, else the const.
func holdCap() time.Duration {
	if d, err := time.ParseDuration(os.Getenv(BackgroundTaskHoldCapEnv)); err == nil && d > 0 {
		return d
	}
	return BackgroundTaskHoldCap
}

// CodexHold counts how long a Codex session has shown a live background
// terminal. Codex reports it as working, so a finish wait never sees the
// session idle: the same cap that bounds a Claude hold bounds this.
type CodexHold struct{ heldMs int }

// Tick adds one poll of pollMs and pauses the ticket once the hold reaches the
// cap; a poll with no background terminal resets the count. Any other agent is
// ignored. finished is true when the agent has an open question: the turn is
// over, so the wait ends as a finish and the question is adopted. The status is
// read once more after the finish debounce, as any finish is.
func (h *CodexHold) Tick(d deps.Deps, p LaunchParams, sessionID string, pollMs int) (finished bool, err error) {
	if p.Agent != agent.AgentCodex {
		return false, nil
	}
	if st, err := d.Runner.Status(p.SessionOrDefault()); err != nil || !st.Background {
		h.heldMs = 0
		return false, nil
	}
	if agentReportCut(p).asked {
		d.Sleep(FinishDebounceMs * time.Millisecond)
		if st, err := d.Runner.Status(p.SessionOrDefault()); err == nil && st.Background {
			return true, nil
		}
		return false, nil
	}
	h.heldMs += pollMs
	if h.heldMs >= int(holdCap()/time.Millisecond) {
		return false, pauseBackgroundTaskHold(p, sessionID, nil, nil)
	}
	return false, nil
}

// BackgroundTaskCheckEvery is how often a held task's process state is read.
const BackgroundTaskCheckEvery = 10 * time.Minute

// checkHeldTasks reads each held task's process state and logs a still-waiting
// line; it types nothing to the agent and never kills a task. A task whose
// process is gone with no notification in the transcript is released, since
// nothing will ever resolve it. A quiet output file is never a reason.
func checkHeldTasks(d deps.Deps, p LaunchParams, sessionID string, s *holdState) (bool, error) {
	released := false
	for id := range s.held {
		reason := fmt.Sprintf("background task %s: state unknown", id)
		if d.ReadBackgroundProcess != nil {
			if proc, err := d.ReadBackgroundProcess(sessionID, id); err == nil && proc.Known {
				if !proc.Alive && !notified(d, p, sessionID, id) {
					s.markGone(id)
					released = true
					if err := p.LogGateEvent(events.BackgroundTaskGateReleased, sessionID, id, fmt.Sprintf("background task %s: process gone, no notification", id)); err != nil {
						return false, err
					}
					continue
				}
				reason = fmt.Sprintf("background task %s: process alive=%t, output %d bytes", id, proc.Alive, proc.OutputBytes)
			}
		}
		if err := p.LogGateEvent(events.BackgroundTaskStillWaiting, sessionID, id, "still waiting, "+reason); err != nil {
			return false, err
		}
	}
	return released, nil
}

// notified reports whether the transcript now shows the task resolved.
func notified(d deps.Deps, p LaunchParams, sessionID, taskID string) bool {
	tr, err := d.ReadBackgroundTasks(p.SessionCwd, sessionID)
	if err != nil {
		return true
	}
	for _, m := range tr.Markers {
		if m.TaskID == taskID {
			return m.Status == transcript.BackgroundTaskResolved
		}
	}
	return false
}

// agentReportCut reads the ticket's report: a finished one with its time, or an
// open question. It is empty when the ticket carries neither (or cannot be read).
func agentReportCut(p LaunchParams) reportCut {
	if p.TicketPath == "" {
		return reportCut{}
	}
	t, err := schema.ParseTicket(p.TicketPath)
	if err != nil {
		return reportCut{}
	}
	switch t.IterationStatus {
	case schema.IterationStatusFinished:
		return reportCut{finishedAt: t.IterationFinishedAt}
	case schema.IterationStatusAsking:
		return reportCut{asked: true}
	}
	return reportCut{}
}

// pauseBackgroundTaskHold ends a hold that reached the cap: it closes each held
// task with a released event, so the gate watcher sees no hold on a paused
// ticket, then pauses the ticket naming the task.
func pauseBackgroundTaskHold(p LaunchParams, sessionID string, tasks []transcript.BackgroundTaskMarker, held map[string]bool) error {
	named := ""
	if len(tasks) > 0 {
		named = tasks[len(tasks)-1].TaskID
	}
	for id := range held {
		named = id
		if err := p.LogGateEvent(events.BackgroundTaskGateReleased, sessionID, id, fmt.Sprintf("background task %s: paused after %s", id, holdCap())); err != nil {
			return err
		}
	}
	subject := "background task " + named
	if named == "" {
		subject = "its background terminal"
	}
	reason := fmt.Sprintf("%s still waited on %s after %s", p.Label, subject, holdCap())
	ticketops.PauseTicket(p.EventSink(), ticketops.PauseRequest{
		ScratchDir: p.ScratchDir, EpicName: p.EpicName, Ticket: p.Ticket, Path: p.TicketPath,
		Type: events.Paused, Kind: events.BackgroundTaskGate, Reason: reason,
		Event: runlog.Event{Agent: p.Agent, Pane: p.Pane, AgentSession: sessionID, Cwd: p.SessionCwd, TaskID: named, LaunchedAt: p.LaunchedAt},
	})
	return &BlockedPausedError{Reason: reason}
}
