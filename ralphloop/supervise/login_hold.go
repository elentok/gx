package supervise

import (
	"cmp"
	"errors"
	"fmt"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/tickets/schema"
)

// AgentReported reports whether the ticket carries an agent report: a question
// (paused (answer)), a finished report or a block report.
func AgentReported(ticketPath string) (bool, error) {
	t, err := schema.ParseTicket(ticketPath)
	if err != nil {
		return false, fmt.Errorf("reading ticket for an agent report: %w", err)
	}
	switch t.IterationStatus {
	case schema.IterationStatusFinished, schema.IterationStatusAsking, schema.IterationStatusBlocked:
		return true, nil
	}
	return false, nil
}

// LoginRetriesError ends a Login hold whose agent still fails after every
// delayed "continue" while the login works.
type LoginRetriesError struct {
	// Agent is the login error that ended the last try.
	Agent claudeauth.AgentError
}

// Error is gx's own pause text: Claude's message names a terminal command.
func (e *LoginRetriesError) Error() string {
	detail := cmp.Or(e.Agent.Code, e.Agent.Name)
	if e.Agent.Status != 0 {
		detail += fmt.Sprintf(" (status %d)", e.Agent.Status)
	}
	return "Claude login error: the agent still fails after 3 tries. Retry to start it again. Error: " + detail + "."
}

// loginTurn is the login error that ended the latest turn, as one report of it saw it.
type loginTurn struct {
	err claudeauth.AgentError
	// seen is read before the report, so what the report itself brings about is
	// not missed.
	seen claudeauth.Snapshot
}

// loginRetries counts the delayed "continue" tries of one Login hold.
type loginRetries struct {
	tries int
	// blocks is the last count seen: a block declared at any time since,
	// during a turn too, starts the tries again.
	blocks uint64
}

// reportFreshLoginError reports the turn's login error. fresh is false for a
// turn without one and for an error line the login has already heard.
func reportFreshLoginError(d deps.Deps, p LaunchParams, sessionID string) (turn loginTurn, fresh bool) {
	if d.ClaudeLogin == nil {
		return loginTurn{}, false
	}
	e, ok := TurnLoginError(d, p, sessionID)
	if !ok {
		return loginTurn{}, false
	}
	seen := d.ClaudeLogin.Snapshot()
	return loginTurn{err: e, seen: seen}, d.ClaudeLogin.ReportAgentError(e)
}

// LoginHeldOpen reports that a held agent has its "continue" and the caller's
// wait loop still has to see that turn end.
func (p LaunchParams) LoginHeldOpen() bool { return p.login != nil }

// endLoginHold drops the open hold and says that the agent waits no more.
func endLoginHold(p *LaunchParams) {
	p.login = nil
	if p.OnLoginHold != nil {
		p.OnLoginHold(nil)
	}
}

// CloseLoginHold ends a hold still open when its wait loop returns with err. A
// server stop leaves the hold standing.
func CloseLoginHold(p *LaunchParams, err error) {
	if p.login != nil && !errors.Is(err, ErrServerStopping) {
		endLoginHold(p)
	}
}

// LoginStopped is ErrServerStopping when gx stops while a hold is open: such a
// turn counts as held, so it must not outlast the server.
func LoginStopped(d deps.Deps, p LaunchParams) error {
	if p.login == nil {
		return nil
	}
	select {
	case <-d.ClaudeLogin.Done():
		return ErrServerStopping
	default:
		return nil
	}
}

// continueHeld sends a held agent its "continue", resuming one whose process
// died. p and sessionID follow the new session: a died one gives no Status, so
// the id is the only way left to its transcript.
func continueHeld(d deps.Deps, p *LaunchParams, sessionID *string) error {
	if p.Resume != nil {
		var status agentrunner.Status
		var err error
		// A runner knows nothing of a gone agent, so it is not asked.
		if !p.Gone {
			status, err = reachableStatus(d, *p)
			if errors.Is(err, ErrRunStopped) || errors.Is(err, ErrServerStopping) {
				return err
			}
		}
		if p.Gone || errors.Is(err, agentrunner.ErrSessionDied) || (err == nil && status.State == agentrunner.StateDone) {
			s, err := p.Resume(*sessionID)
			if err != nil {
				select {
				case <-d.ClaudeLogin.Done():
					return ErrServerStopping
				default:
					return fmt.Errorf("resuming %s after a Claude login hold: %w", p.Label, err)
				}
			}
			p.Session, p.Pane, p.Gone = s, s.ID, false
			*sessionID = cmp.Or(s.SessionID, *sessionID)
			return nil
		}
	}
	if err := promptHeld(d, p, sessionID); err != nil {
		return fmt.Errorf("re-prompting %s after a Claude login hold: %w", p.Label, err)
	}
	return nil
}

// promptHeld sends "continue" and waits out an unreachable holder inside the
// hold. A send that failed part way may still have started the turn, so the
// turn counter from before it decides whether to send again; a died or done
// agent takes the resume path. The PTY prompt first submits gx's own unsent
// text and waits for that turn to end before it types, so a second send is safe.
func promptHeld(d deps.Deps, p *LaunchParams, sessionID *string) error {
	before, beforeErr := d.Runner.Status(p.SessionOrDefault())
	for {
		err := PromptIdle(d, *p, "continue")
		if !errors.Is(err, holder.ErrHolderUnreachable) {
			return err
		}
		status, serr := reachableStatus(d, *p)
		switch {
		case errors.Is(serr, ErrRunStopped) || errors.Is(serr, ErrServerStopping):
			return serr
		case p.Resume != nil && (errors.Is(serr, agentrunner.ErrSessionDied) || (serr == nil && status.State == agentrunner.StateDone)):
			return continueHeld(d, p, sessionID)
		case serr != nil:
			return serr
		case status.State == agentrunner.StateWorking || (beforeErr == nil && status.Turn != before.Turn):
			return nil
		}
	}
}

// reachableStatus is the Status of p's session once its PTY holder answers: a
// "continue" sent before that fails and drops the hold.
func reachableStatus(d deps.Deps, p LaunchParams) (agentrunner.Status, error) {
	for {
		status, err := d.Runner.Status(p.SessionOrDefault())
		if !errors.Is(err, holder.ErrHolderUnreachable) {
			return status, err
		}
		if p.stopped() {
			return status, ErrRunStopped
		}
		select {
		case <-d.ClaudeLogin.Done():
			return status, ErrServerStopping
		case <-time.After(holdPoll(d)):
		}
	}
}

// holdPoll is how often a hold looks for what no channel tells it.
func holdPoll(d deps.Deps) time.Duration {
	return cmp.Or(d.GuardPoll, SmartZonePollMs*time.Millisecond)
}

func (p LaunchParams) stopped() bool { return p.Stopped != nil && p.Stopped() }

// waitLoginWorks returns once the login does not block. A run gx stops, during
// the wait or just before the login works, ends it with ErrRunStopped.
func waitLoginWorks(d deps.Deps, p LaunchParams) error {
	for {
		// Taken before the read, so no change falls between the two.
		changed := d.ClaudeLogin.Changed()
		blocking := d.ClaudeLogin.Snapshot().Blocking
		if p.stopped() {
			return ErrRunStopped
		}
		if !blocking {
			return nil
		}
		select {
		case <-changed:
		case <-d.ClaudeLogin.Done():
			return ErrServerStopping
		// A stop mark changes nothing in the login.
		case <-time.After(holdPoll(d)):
		}
	}
}

// HoldClaudeLogin is what a wait loop calls when a turn ends, with died set for
// a turn that died with its process (a headless exit). It keeps an agent whose
// turn ended on a new login error in place until the login works, then sends it
// "continue", or resumes it through p.Resume if it died, writing the new session
// to p and sessionID. The caller's loop watches the turn that starts, so every
// guard and timeout applies to it, and calls here again when it ends. A hold has
// no time limit, but an agent that keeps failing while the login works ends it
// with a LoginRetriesError.
//
// held is true when the caller must go on waiting. Else its finish checks run,
// or its died error stands.
func HoldClaudeLogin(d deps.Deps, p *LaunchParams, sessionID *string, died error) (held bool, err error) {
	if died != nil && (p.Resume == nil || !errors.Is(died, agentrunner.ErrSessionDied)) {
		// An unreachable holder is no death: the server re-adopts the session and
		// waits again, and a report here would make the error line stale for it.
		if !errors.Is(died, holder.ErrHolderUnreachable) {
			ReportLoginError(d, *p, *sessionID)
		}
		return false, nil
	}
	if p.login != nil && died == nil {
		// A fresh start can get its session id only once its turn runs.
		if status, err := d.Runner.Status(p.SessionOrDefault()); err == nil {
			*sessionID = cmp.Or(status.SessionID, *sessionID)
		}
	}
	if turn, fresh := reportFreshLoginError(d, *p, *sessionID); fresh {
		// A report sent before the error still counts: the finish checks run.
		reported, err := heldAgentReported(*p)
		if err != nil {
			return false, err
		}
		if !reported {
			return runLoginHold(d, p, sessionID, turn, nil)
		}
	}
	if p.login == nil || died != nil {
		return false, nil
	}
	endLoginHold(p)
	p.EventSink().IterationResumed(p.Ticket, p.Label, runlog.PauseClaudeLogin)
	// Looked at once more: the agent can die right after its turn ends.
	return true, p.LogLifecycleEvent(string(events.Resumed), *sessionID)
}

// WaitClaudeLogin holds back the start of a queue agent while the Claude login
// blocks, and returns once it works. hold names the agent in ToStart. A zero
// Since is a fresh wait; else it is the wait a gx restart saved, which is
// reported again, so the run keeps its slot state, and not logged twice. A run
// gx stops, during the wait or just before the login works, ends it with
// ErrRunStopped.
func WaitClaudeLogin(d deps.Deps, p LaunchParams, hold claudeauth.LoginHold) error {
	if p.Agent != agent.AgentClaude || d.ClaudeLogin == nil {
		return nil
	}
	report := func(hold *claudeauth.LoginHold) {
		if p.OnLoginHold != nil {
			p.OnLoginHold(hold)
		}
	}
	if hold.Since.IsZero() {
		if !d.ClaudeLogin.Snapshot().Blocking {
			return nil
		}
		hold.Since = d.Now()
		report(&hold)
		reason := "the Claude login does not work: " + p.Label + " is not started"
		p.EventSink().IterationPaused(p.Ticket, p.Label, runlog.PauseClaudeLogin, reason)
		if err := p.LogAgentEvent(string(events.LoginHeld), "", reason); err != nil {
			report(nil)
			return err
		}
	} else {
		report(&hold)
	}
	if err := waitLoginWorks(d, p); err != nil {
		if errors.Is(err, ErrRunStopped) {
			report(nil)
		}
		return err
	}
	report(nil)
	p.EventSink().IterationResumed(p.Ticket, p.Label, runlog.PauseClaudeLogin)
	return p.LogLifecycleEvent(string(events.Resumed), "")
}

// SavedHold is the Login hold a gx restart left on a reattached run.
type SavedHold struct {
	hold *claudeauth.LoginHold
	// Gone is set when the agent did not outlive the restart.
	Gone bool
}

// NewSavedHold is the saved hold of a run whose agent is gone or not.
func NewSavedHold(hold *claudeauth.LoginHold, gone bool) *SavedHold {
	return &SavedHold{hold: hold, Gone: gone}
}

// Peek is the hold nothing has taken yet, else nil. s may be nil.
func (s *SavedHold) Peek() *claudeauth.LoginHold {
	if s == nil {
		return nil
	}
	return s.hold
}

// Take is Peek for the wait that goes on with the hold: a hold is entered only
// once, so later calls get nil.
func (s *SavedHold) Take() *claudeauth.LoginHold {
	h := s.Peek()
	if h != nil {
		s.hold = nil
	}
	return h
}

// ResumeLoginHold goes on with a hold saved before a gx restart. Its error line
// is old, so unlike HoldClaudeLogin it asks for no fresh report. held is false
// when the agent has reported and the caller's finish checks run.
func ResumeLoginHold(d deps.Deps, p *LaunchParams, sessionID *string, saved claudeauth.LoginHold, gone bool) (held bool, err error) {
	if d.ClaudeLogin == nil {
		return false, nil
	}
	reported, err := heldAgentReported(*p)
	if err != nil {
		return false, err
	}
	if reported {
		endLoginHold(p)
		return false, nil
	}
	p.Gone = gone
	*sessionID = cmp.Or(*sessionID, saved.Session)
	turn := loginTurn{
		err:  claudeauth.AgentError{Name: saved.Error, Code: saved.Code, Status: saved.Status},
		seen: claudeauth.Snapshot{Releases: saved.Releases, Successes: saved.Successes},
	}
	return runLoginHold(d, p, sessionID, turn, &saved)
}

func heldAgentReported(p LaunchParams) (bool, error) {
	path := cmp.Or(p.ReportPath, p.TicketPath)
	if path == "" {
		return false, nil
	}
	return AgentReported(path)
}

// errHeldReported ends waitLoginRetry when the held agent reported.
var errHeldReported = errors.New("the held agent reported during the Claude login hold")

// heldReportedDuringWait is heldAgentReported where a read error is no failure:
// the next poll looks again.
func heldReportedDuringWait(p LaunchParams) bool {
	reported, err := heldAgentReported(p)
	return err == nil && reported
}

// endHoldOnReport ends a hold whose agent reported during the wait, with no
// "continue". held is true while the agent's session lives: the report is sent
// mid-turn, so the caller's wait loop must see the turn settle first.
func endHoldOnReport(d deps.Deps, p *LaunchParams, sessionID string) (held bool, err error) {
	endLoginHold(p)
	p.EventSink().IterationResumed(p.Ticket, p.Label, runlog.PauseClaudeLogin)
	err = p.LogLifecycleEvent(string(events.Resumed), sessionID)
	if p.Gone {
		return false, err
	}
	_, statusErr := d.Runner.Status(p.SessionOrDefault())
	alive := statusErr == nil || errors.Is(statusErr, holder.ErrHolderUnreachable)
	return alive, err
}

// runLoginHold is the hold itself, from turn's error or, when saved is set,
// from where a restart left it, up to the "continue". It leaves the hold open.
func runLoginHold(d deps.Deps, p *LaunchParams, sessionID *string, turn loginTurn, saved *claudeauth.LoginHold) (held bool, err error) {
	report := func(hold *claudeauth.LoginHold) {
		if p.OnLoginHold != nil {
			p.OnLoginHold(hold)
		}
	}
	// A failed hold is over too, else a recovered agent would still read as
	// waiting. A server stop is not a failure: the hold stands.
	defer func() {
		if err != nil && !errors.Is(err, ErrServerStopping) {
			endLoginHold(p)
		}
	}()
	retries := loginRetries{blocks: turn.seen.Blocks}
	switch {
	case saved != nil:
		retries = loginRetries{tries: saved.Tries, blocks: saved.Blocks}
	case p.login != nil:
		// The turn after "continue" failed too: the tries go on.
		retries = *p.login
	}
	var hold claudeauth.LoginHold
	if saved != nil {
		hold = *saved
		// Heard again, so what follows a hold (the merge lock's mark) is back
		// after the restart.
		report(&hold)
	} else {
		hold = claudeauth.LoginHold{
			Error: turn.err.Name, Code: turn.err.Code, Status: turn.err.Status, Since: d.Now(), Session: *sessionID,
			Tries: retries.tries, Blocks: retries.blocks, Releases: turn.seen.Releases, Successes: turn.seen.Successes,
		}
		report(&hold)
		reason := fmt.Sprintf("Claude login error: %s, status %d", hold.Error, hold.Status)
		p.EventSink().IterationPaused(p.Ticket, p.Label, runlog.PauseClaudeLogin, reason)
		if err := p.LogAgentEvent(string(events.LoginHeld), *sessionID, reason); err != nil {
			return true, err
		}
	}
	// A hold saved as Working had its "continue" sent: only a gone agent needs
	// it again.
	sent := hold.Working
	if !sent {
		save := func(due time.Time) {
			hold.Due, hold.Tries, hold.Blocks = due, retries.tries, retries.blocks
			report(&hold)
		}
		if err := waitLoginRetry(d, *p, turn, &retries, hold.Due, save); err != nil {
			if errors.Is(err, errHeldReported) {
				return endHoldOnReport(d, p, *sessionID)
			}
			return true, err
		}
		// Before the prompt, so the run counts again as the agent starts.
		hold.Working, hold.Due, hold.Tries, hold.Blocks = true, time.Time{}, retries.tries, retries.blocks
		report(&hold)
	} else if p.Gone && d.ClaudeLogin.Snapshot().Blocking {
		// gx starts no agent while the login blocks. Not waitLoginRetry: the
		// "continue" was sent already, so this wait spends no try.
		hold.Working = false
		report(&hold)
		if err := waitLoginWorks(d, *p); err != nil {
			return true, err
		}
		hold.Working = true
		report(&hold)
	}
	if !sent || p.Gone {
		if err := continueHeld(d, p, sessionID); err != nil {
			return true, err
		}
		if hold.Session != *sessionID {
			hold.Session = *sessionID
			report(&hold)
		}
	}
	p.login = &retries
	return true, nil
}

// waitLoginRetry waits until the held agent is due a "continue": at once on a
// release since its turn, else a retry delay after a successful test request.
// A session that is gone ends the wait with its error, and so does a died one
// that p cannot resume; one with an unreachable holder does not. A run gx stops
// ends it with ErrRunStopped. savedDue is the delay a restart interrupted, and save
// hears the due time of each new one.
func waitLoginRetry(d deps.Deps, p LaunchParams, turn loginTurn, r *loginRetries, savedDue time.Time, save func(due time.Time)) error {
	delays := d.ClaudeLogin.RetryDelays()
	var due <-chan struct{}
	drop := func() {}
	defer func() { drop() }()
	waiting, elapsed := false, false
	if !savedDue.IsZero() {
		due, drop = d.ClaudeLogin.After(savedDue.Sub(d.ClaudeLogin.Now()))
		waiting = true
	}
	for {
		// Taken before the read, so no change falls between the two.
		changed := d.ClaudeLogin.Changed()
		s := d.ClaudeLogin.Snapshot()
		if p.stopped() {
			return ErrRunStopped
		}
		if heldReportedDuringWait(p) {
			return errHeldReported
		}
		if s.Blocks > r.blocks {
			r.tries, r.blocks = 0, s.Blocks
			drop()
			due, waiting, elapsed = nil, false, false
		}
		succeeded := s.Successes > turn.seen.Successes
		switch {
		case s.Blocking:
		// Before the release: an unclear state that a success ends releases too,
		// and would otherwise repeat without end.
		case succeeded && r.tries >= len(delays):
			return &LoginRetriesError{Agent: turn.err}
		case s.Releases > turn.seen.Releases:
			return nil
		case elapsed && s.State != claudeauth.StateUnclear:
			r.tries++
			return nil
		case succeeded && !waiting:
			due, drop = d.ClaudeLogin.After(delays[r.tries])
			waiting = true
			save(d.ClaudeLogin.Now().Add(delays[r.tries]))
		}
		select {
		case <-due:
			due, elapsed = nil, true
		case <-changed:
		case <-d.ClaudeLogin.Done():
			return ErrServerStopping
		case <-time.After(holdPoll(d)):
			// A runner knows nothing of an agent a restart lost.
			_, err := d.Runner.Status(p.SessionOrDefault())
			// Before the session error: a report wins over a session that ended
			// between two polls.
			if err != nil && heldReportedDuringWait(p) {
				return errHeldReported
			}
			if err != nil && !errors.Is(err, holder.ErrHolderUnreachable) && (p.Resume == nil || (!p.Gone && !errors.Is(err, agentrunner.ErrSessionDied))) {
				return fmt.Errorf("%s ended during a Claude login hold: %w", p.Label, err)
			}
		}
	}
}
