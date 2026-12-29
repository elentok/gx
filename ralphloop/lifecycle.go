package ralphloop

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/elentok/gx/ralphloop/agent/agentskill"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/supervise"
	"github.com/elentok/gx/ralphloop/supervise/startprompt"
	"github.com/elentok/gx/ralphloop/ticketops"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// ticketAddress is the canonical "project:epic/NN" address of the ticket
// file at ticketPath (<root>/<epic>/issues/NN-<slug>.md), the only form
// iteration prompts hand to agents.
func ticketAddress(t tickets.Ticket) string {
	a, _ := tickets.AddressOfPath(t.Path, t.Identifier)
	return a.String()
}

// FinishOutcome is how a finished iteration ended without an error: the ticket
// merged, was released, or paused with a status and kind. A failed finish is the
// error return of FinishIteration, never an outcome.
type FinishOutcome struct {
	Merged bool
	// Released is a blocked claim given back: the ticket is open again behind its
	// blocker, with no worktree, branch or session.
	Released bool
	// Cancelled is a commitless attempt closed as cancelled by a finish check:
	// neither merged nor paused. Reason is why.
	Cancelled bool
	Status    schema.Status // the pause status; empty when Merged
	Kind      events.Kind
	// Reason is the pause's own reason, as its run-log event recorded it.
	Reason string
	// Announced is a pause its writer already told the Person of.
	Announced bool
}

// OneIteration is the fixed input of a single-ticket iteration driven from
// outside Run (the server's runner). Label, branch and worktree names come out
// of the same helpers Run uses, so both orchestrators leave identical state.
type OneIteration struct {
	WritableDirectories []string
	// CodexPassEnv adds the Codex shell-environment overrides to the launch.
	CodexPassEnv bool

	RepoDir     string
	WorkspaceID string
	Epic        string
	ScratchDir  string
	Agent       agent.AgentKind
	Ticket      tickets.Ticket
	// RootBase is the ref the epic's feature branch is created from when it
	// does not exist yet; "" starts it at the repo's HEAD.
	RootBase string
	// LeafBase is the identifier of the unmerged sibling whose iteration branch
	// the ticket starts from; "" starts it at the feature tip.
	LeafBase string
	// TargetTip is a merge ticket's merge target SHA at claim; "" for any other ticket.
	TargetTip string
	// Model and Effort are what the ticket's conflict-resolution agent starts
	// under; empty leaves the agent's own default.
	Model  string
	Effort string
	// ResumeSessionID is the session the server's launch asks a runner to
	// continue; "" starts the agent cold.
	ResumeSessionID string
	// KeepAskedAgent: see iterationParams.KeepAskedAgent.
	KeepAskedAgent bool
	// Sink hears the finish path's events; nil hears nothing.
	Sink runlog.EventSink
	// StallNudgeDelay is how long an idle agent with no question and no finished
	// report waits before the one stall nudge; zero sends none.
	StallNudgeDelay time.Duration
	// Runner is the runner the agent runs on. It picks how a block pauses: see
	// PausesAtOnce.
	Runner agentrunner.Choice
	// SmartZone is the context-token ceiling the iteration's agent is held to,
	// the same as the SmartZone run option; zero means agent.DefaultSmartZone.
	SmartZone int
	// ContextCap is the run's supervise.ContextCapState, so that repeated waits
	// on this value interrupt the agent once; nil gives each wait its own.
	ContextCap *supervise.ContextCapState
	// OnRateLimit hears the wait loop's rate-limit hold: (true, resetAt) when it
	// starts or the reset changes (zero resetAt: no known reset), (false, zero)
	// when it ends. Nil hears nothing.
	OnRateLimit func(limited bool, resetAt time.Time)
	// OnRateLimitContinued hears each time the hold is past its wait for the
	// reset and the agent is on its own again. Nil hears nothing.
	OnRateLimitContinued func()
	// OnLoginHold hears the Login hold: the hold when it starts or changes, nil
	// when it ends. Nil hears nothing.
	OnLoginHold func(hold *claudeauth.LoginHold)
	// Stopped: see supervise.LaunchParams.Stopped.
	Stopped func() bool
	// Resume: see supervise.LaunchParams.Resume.
	Resume func(sessionID string) (agentrunner.Session, error)
	// ResumeHold is the Login hold a gx restart left: the first wait goes
	// straight into it.
	ResumeHold *supervise.SavedHold
	// TurnEndedWhileDown marks a gone agent whose turn ended while gx was down,
	// with no saved hold: the first wait asks for its login error.
	TurnEndedWhileDown bool
	// ResumePrompt replaces the skill prompt of a launch that resumes; a cold
	// start keeps the skill prompt.
	ResumePrompt string
	// RebaseNote is extra launch-note text for a cold start after a rebase.
	RebaseNote string
	// Context cancels the launch's dependency install; nil means
	// context.Background().
	Context context.Context
	// OnDepsStart and OnDepsDone are called around the dependency install, when
	// the ticket has one (a scratch commitless ticket has none). Nil hears nothing.
	OnDepsStart func()
	OnDepsDone  func()
	// OnSetupStart is called just before the first setup command, when the
	// worktree has a setup list. Nil hears nothing.
	OnSetupStart func()
	// LongTicketTurns is the assistant-turn count at which OnLongTicket is
	// called, once per launch; zero or a nil callback means no alert.
	LongTicketTurns int
	OnLongTicket    func(turns int)
	// LaunchedAt: see supervise.LaunchParams.
	LaunchedAt time.Time
}

// PausesAtOnce reports whether a block pauses the ticket with no dwell: a
// headless Claude agent's block is a tracker fact, not a pane guess. Every
// other runner and agent dwells first, since its block is read off a screen.
func (o OneIteration) PausesAtOnce() bool {
	return o.Agent == agent.AgentClaude && o.Runner == agentrunner.ChoiceHeadless
}

func (o OneIteration) smartZone() int {
	if o.SmartZone <= 0 {
		return agent.DefaultSmartZone
	}
	return o.SmartZone
}

func (o OneIteration) sink() runlog.EventSink {
	if o.Sink == nil {
		return runlog.NoopEventSink{}
	}
	return o.Sink
}

// IterationWorktree is what PrepareIteration made for one ticket.
type IterationWorktree struct {
	Path            string
	Branch          string
	Label           string
	base            string
	featureWorktree string
	worktreeDir     string
	// keep marks a directory the ticket does not own (a commitless scratch
	// one-off's, or the feature worktree a merge ticket runs in), so it is never
	// removed when the ticket ends.
	keep bool
}

// PrepareIteration creates the epic's feature worktree and the ticket's
// iteration worktree off the feature tip, and installs dependencies in the
// iteration worktree.
func PrepareIteration(d deps.Deps, o OneIteration) (IterationWorktree, error) {
	w, err := addIterationWorktrees(d, o)
	if err != nil {
		return IterationWorktree{}, err
	}
	if err := installDepsIn(d, o, w.Path, false); err != nil {
		return IterationWorktree{}, discardAfterInstallFailure(err, DiscardIteration(d, o, w))
	}
	return w, nil
}

func addIterationWorktrees(d deps.Deps, o OneIteration) (IterationWorktree, error) {
	wtDir, err := d.WorktreeDir(o.RepoDir)
	if err != nil {
		return IterationWorktree{}, fmt.Errorf("resolving worktree directory for %q: %w", o.RepoDir, err)
	}
	featurePath := filepath.Join(wtDir, o.Epic)
	worktree.Lock.Lock()
	defer worktree.Lock.Unlock()
	if err := addFeatureWorktree(d, o, featurePath); err != nil {
		return IterationWorktree{}, fmt.Errorf("creating feature worktree for branch %q: %w", o.Epic, err)
	}
	branch := worktree.IterationBranch(o.Epic, o.Ticket.Identifier)
	baseRef := o.Epic
	if o.LeafBase != "" {
		baseRef = worktree.IterationBranch(o.Epic, o.LeafBase)
	}
	base, err := d.RevParse(featurePath, baseRef)
	if err != nil {
		return IterationWorktree{}, fmt.Errorf("resolving %s tip: %w", baseRef, err)
	}
	path := worktree.IterationWorktreePath(wtDir, o.Epic, o.Ticket.Identifier)
	if err := d.AddWorktree(o.RepoDir, path, branch, base); err != nil {
		return IterationWorktree{}, fmt.Errorf("creating iteration worktree: %w", err)
	}
	return IterationWorktree{
		Path: path, Branch: branch, Label: worktree.IterationLabel(o.Epic, o.Ticket.Identifier),
		base: base, featureWorktree: featurePath, worktreeDir: wtDir,
	}, nil
}

// Base is the feature tip the iteration branched from. A server that restarts
// mid-iteration persists it and hands it back to ResumeIteration.
func (w IterationWorktree) Base() string { return w.base }

// ResumeIteration rebuilds the handle PrepareIteration made for a ticket whose
// worktree already exists, without touching git.
func ResumeIteration(d deps.Deps, o OneIteration, base string) (IterationWorktree, error) {
	wtDir, err := d.WorktreeDir(o.RepoDir)
	if err != nil {
		return IterationWorktree{}, fmt.Errorf("resolving worktree directory for %q: %w", o.RepoDir, err)
	}
	return IterationWorktree{
		Path: worktree.IterationWorktreePath(wtDir, o.Epic, o.Ticket.Identifier), Branch: worktree.IterationBranch(o.Epic, o.Ticket.Identifier),
		Label: worktree.IterationLabel(o.Epic, o.Ticket.Identifier),
		base:  base, featureWorktree: filepath.Join(wtDir, o.Epic), worktreeDir: wtDir,
	}, nil
}

// DiscardIteration removes a prepared iteration's worktree and branch, for a
// launch that failed before the agent produced anything.
func DiscardIteration(d deps.Deps, o OneIteration, w IterationWorktree) error {
	return finishCleanup(d, o.RepoDir, w.featureWorktree, w.Path, w.Branch, agentrunner.Session{}, true)
}

// FinishIteration runs a finished agent through the shared finish path: pause
// on a paused (answer) or zero-commit finish, otherwise merge the commits onto the
// feature branch, mark the ticket done and clean up. A deferred merge (lock
// held) is an error, like any failed finish; the caller pauses it.
func FinishIteration(d deps.Deps, o OneIteration, w IterationWorktree, pane string) (FinishOutcome, error) {
	p := iterationParams{
		WritableDirectories: o.WritableDirectories,
		CodexPassEnv:        o.CodexPassEnv,
		WorkspaceID:         o.WorkspaceID,
		RepoDir:             o.RepoDir,
		WorktreeDir:         w.worktreeDir,
		FeatureWorktree:     w.featureWorktree,
		FeatureBranch:       o.Epic,
		Agent:               o.Agent,
		Runner:              runnerName(d),
		Label:               w.Label,
		Model:               o.Model,
		Effort:              o.Effort,
		Skill:               agent.DefaultWorkerSkill,
		KeepAskedAgent:      o.KeepAskedAgent,
		Ticket:              o.Ticket,
		ScratchDir:          o.ScratchDir,
		SmartZone:           o.smartZone(),
		Gate:                supervise.NewGate(),
		Sink:                o.sink(),
		contextCap:          o.ContextCap,
		launchedAt:          o.LaunchedAt,
		onLoginHold:         o.OnLoginHold,
		stopped:             o.Stopped,
		resumeHold:          o.ResumeHold,
	}
	sessionID := supervise.RecordLiveSession(d, w.Label, o.Ticket.Path)
	report, err := finishIteration(d, p, w.Path, pane, w.base, w.Branch, sessionID)
	if report == adoptedReleased {
		return FinishOutcome{Released: true}, nil
	}
	var built *builtAwaitingMergeError
	if err != nil && !errors.As(err, &built) {
		return FinishOutcome{}, err
	}
	if built != nil {
		if err := mergeBuilt(d, p, built); err != nil {
			return FinishOutcome{}, err
		}
	}
	t, err := schema.ParseTicket(o.Ticket.Path)
	if err != nil {
		return FinishOutcome{}, fmt.Errorf("reading finished ticket: %w", err)
	}
	if t.Status == schema.StatusDone {
		return FinishOutcome{Merged: true}, nil
	}
	// A ticket that neither merged nor paused is stuck with nobody told why;
	// fail the finish so the caller pauses it with a reason.
	if t.PausedClass() == "" {
		return FinishOutcome{}, fmt.Errorf("iteration ended with the ticket %s and no pause recorded", t.Status)
	}
	return pausedOutcome(o, t), nil
}

// pausedOutcome is the outcome of a finish that left t paused. Kind is never
// blank and Reason never empty, so a person is always told something true.
func pausedOutcome(o OneIteration, t schema.Ticket) FinishOutcome {
	kind := events.Kind(t.PauseReason)
	if kind == "" {
		kind = events.IterationError
	}
	reason := latestPauseReason(o.ScratchDir, o.Epic, o.Ticket.Identifier)
	if reason == "" {
		reason = "the run log had no pause reason; see " + runlog.RunLogPath(o.ScratchDir, o.Epic)
	}
	return FinishOutcome{Status: t.PausedClass().LegacyStatus(), Kind: kind, Reason: reason}
}

// latestPauseReason is the reason of the ticket's most recent pause event, or ""
// when the run log has none.
func latestPauseReason(scratchDir, epic, ticket string) string {
	ev, _ := runlog.LatestPauseEvent(scratchDir, epic, ticket)
	return ev.Reason
}

// runnerName names d's runner, "" when it has none.
func runnerName(d deps.Deps) string {
	if d.Runner == nil {
		return ""
	}
	return d.Runner.Name()
}

// mergeDeferCap bounds how long mergeBuilt waits out a held merge lock before it
// gives up and lets the caller pause the ticket. It outlasts a whole conflict
// resolution (conflictResolutionTimeoutMs) by the lock holder, plus its own.
// Time the holder spends in a Login hold does not count: a hold has no limit.
// The value lives in ralphloop/merge so a rebase's lock wait shares it.
const mergeDeferCap = merge.MergeDeferCap

// WaitIterationFinished blocks until the agent in session s has really
// finished its turn, the way the in-process loop does: a first idle/done is
// debounced, and an outstanding backgrounded shell command in the transcript
// keeps holding. Without this a long test run in the background reads as a
// finish, and the ticket is paused zero-commit before the agent commits.
func WaitIterationFinished(d deps.Deps, o OneIteration, w IterationWorktree, s agentrunner.Session) (err error) {
	until := supervise.RunnerFinishStates
	waitStates := append(slices.Clone(until), agentrunner.StateBlocked)
	p := supervise.LaunchParams{
		Label: w.Label, Agent: o.Agent, Runner: runnerName(d), Session: s, Pane: s.ID, SessionCwd: w.Path, Sink: o.sink(),
		ScratchDir: o.ScratchDir, EpicName: o.Epic, Ticket: o.Ticket.Identifier, TicketPath: o.Ticket.Path,
		TicketData: o.Ticket, SmartZone: o.smartZone(), ContextCap: cmp.Or(o.ContextCap, new(supervise.ContextCapState)), Model: o.Model,
		LongTicketTurns: o.LongTicketTurns, OnLongTicket: o.OnLongTicket, LaunchedAt: o.LaunchedAt,
		OnLoginHold: o.OnLoginHold,
		Stopped:     o.Stopped,
	}
	defer func() {
		// The server re-adopts an unreachable holder and waits again with this
		// hold as a saved one.
		if !errors.Is(err, holder.ErrHolderUnreachable) {
			supervise.CloseLoginHold(&p, err)
		}
	}()
	in := supervise.WatchPersonInput(d.Runner, s)
	defer func() { in.Close() }()
	p.Input = in
	// A died session no longer answers Status, so keep the last id it gave.
	status, _ := d.Runner.Status(s)
	lastSessionID := status.SessionID
	if o.Resume != nil {
		// The wait follows the resumed agent.
		p.Resume = func(id string) (agentrunner.Session, error) {
			resumed, err := o.Resume(id)
			if err == nil {
				in.Close()
				s, in = resumed, supervise.WatchPersonInput(d.Runner, resumed)
				p.Input = in
			}
			return resumed, err
		}
	}
	ccap := supervise.NewContextCap(p, p.SmartZone)
	mguard := supervise.NewModelGuard(d, p)
	lguard := supervise.NewLongTicketGuard(d, p)
	// guardTick is the guards of one poll of a running turn. acted reports that
	// the cap interrupted it.
	guardTick := func(sessionID string) (acted bool, err error) {
		if err := mguard.Tick(d, p, sessionID); err != nil {
			return false, err
		}
		lguard.Tick(d, p, sessionID)
		return ccap.Tick(d, p, sessionID)
	}
	if saved := o.ResumeHold.Take(); saved != nil {
		// A gone agent gave no Status above.
		lastSessionID = cmp.Or(lastSessionID, s.SessionID)
		if _, err := supervise.ResumeLoginHold(d, &p, &lastSessionID, *saved, o.ResumeHold.Gone); err != nil {
			return err
		}
	}
	if o.TurnEndedWhileDown {
		p.Gone = true
		lastSessionID = cmp.Or(lastSessionID, s.SessionID)
		// Not held: the agent is gone, so there is nothing to wait for.
		if held, err := supervise.HoldClaudeLogin(d, &p, &lastSessionID, nil); err != nil || !held {
			return err
		}
	}
	elapsedMs := 0
	nudged := false
	outageResends := 0
	var codexHold supervise.CodexHold
	for {
		poll := ccap.PollInterval(cmp.Or(d.GuardPoll, supervise.SmartZonePollMs*time.Millisecond))
		st, err := d.Runner.Wait(s, waitStates, poll)
		if err != nil {
			if errors.Is(err, agentrunner.ErrTimeout) {
				if err := supervise.LoginStopped(d, p); err != nil {
					return err
				}
				sessionID := ""
				if status, err := d.Runner.Status(s); err == nil {
					sessionID = status.SessionID
					lastSessionID = cmp.Or(sessionID, lastSessionID)
				}
				if finished, err := codexHold.Tick(d, p, sessionID, int(poll/time.Millisecond)); err != nil {
					return err
				} else if finished {
					return nil
				}
				if _, err := guardTick(sessionID); err != nil {
					return err
				}
				// A timeout means the agent is still working: the outage that spent
				// the re-sends is over unless the classifier still gives no verdict.
				if outageResends > 0 && !classifierOutage(d, p, s) {
					outageResends = 0
				}
				continue
			}
			if held, herr := supervise.HoldClaudeLogin(d, &p, &lastSessionID, err); herr != nil {
				return herr
			} else if held {
				continue
			}
			return err
		}
		lastSessionID = cmp.Or(st.SessionID, lastSessionID)
		// A limit holds the agent in place before any blocked pause or finish check.
		if resetAt, limited, _, _ := supervise.RunnerRateLimit(d, p); limited {
			if err := supervise.HoldRateLimit(d, o.OnRateLimit, o.OnRateLimitContinued, p, waitStates, resetAt); err != nil {
				return err
			}
			continue
		}
		if st.State == agentrunner.StateBlocked {
			if o.Ticket.Type == string(schema.TypeJudge) {
				cleared, err := failBlockedJudge(d, o, p, st)
				if cleared {
					continue
				}
				return err
			}
			if o.PausesAtOnce() {
				return supervise.PauseBlockedAtOnce(d, p, o.Ticket.Path, st)
			}
			reason, paused, err := supervise.DwellThenPauseBlocked(d, p, o.Runner, supervise.RecordLiveSession(d, w.Label, o.Ticket.Path))
			if err != nil {
				return err
			}
			if paused {
				return &supervise.BlockedPausedError{Reason: reason}
			}
			continue
		}
		// A classifier outage ends the turn without the agent choosing to: re-send
		// "continue" at growing delays instead of reading a finish.
		outage := classifierOutage(d, p, s)
		if !outage {
			outageResends = 0
		} else if outageResends < len(classifierResendDelays) {
			in.Sleep(d, classifierResendDelay(outageResends))
			outageResends++
			if classifierOutage(d, p, s) {
				if err := d.Runner.Prompt(s, classifierResendText); err != nil && !errors.Is(err, agentrunner.ErrNotReady) {
					return fmt.Errorf("re-sending continue to %s: %w", w.Label, err)
				}
			}
			continue
		} else {
			return pauseClassifierOutage(d, p, w, o)
		}
		confirmed, err := supervise.ConfirmFinished(d, in, s, until)
		if err != nil {
			if held, herr := supervise.HoldClaudeLogin(d, &p, &lastSessionID, err); herr != nil {
				return herr
			} else if held {
				continue
			}
			return fmt.Errorf("confirming %s finished: %w", w.Label, err)
		}
		if !confirmed {
			continue
		}
		if held, err := supervise.HoldClaudeLogin(d, &p, &lastSessionID, nil); err != nil {
			return err
		} else if held {
			continue
		}
		sessionID := supervise.RecordLiveSession(d, w.Label, o.Ticket.Path)
		held, err := ccap.Deliver(d, p, sessionID)
		if err != nil {
			return err
		}
		if held {
			continue
		}
		woken := supervise.WokenTurnGuard{Cap: ccap, Tick: func() (bool, error) {
			return guardTick(sessionID)
		}, Login: func() (bool, error) {
			return supervise.HoldClaudeLogin(d, &p, &lastSessionID, nil)
		}}
		confirmed, err = supervise.WaitForBackgroundTasks(d, p, sessionID, until, &elapsedMs, woken)
		if err != nil {
			return err
		}
		if !confirmed {
			continue
		}
		// The nudge tells the agent to run gx, which an outage fails too.
		if nudged || o.StallNudgeDelay <= 0 || outage {
			return nil
		}
		nudgedNow, again, err := nudgeIfStalled(d, in, o, w, s, until, p, sessionID)
		if err != nil {
			return err
		}
		if !again {
			return nil
		}
		nudged = nudged || nudgedNow
	}
}

// pauseClassifierOutage pauses the ticket once the re-sends are used up and
// the classifier still gives no verdict.
func pauseClassifierOutage(d deps.Deps, p supervise.LaunchParams, w IterationWorktree, o OneIteration) error {
	reason := fmt.Sprintf("%s: the classifier gave no verdict after %d re-sends of %q", w.Label, len(classifierResendDelays), classifierResendText)
	ticketops.PauseTicket(p.EventSink(), ticketops.PauseRequest{
		ScratchDir: p.ScratchDir, EpicName: p.EpicName, Ticket: p.Ticket, Path: p.TicketPath,
		Type: events.Paused, Kind: events.ClassifierOutage, Reason: reason,
		Event: p.PauseEvent(supervise.RecordLiveSession(d, w.Label, o.Ticket.Path)),
	})
	return &supervise.BlockedPausedError{Reason: reason}
}

// classifierResendDelays are the waits before each "continue" re-send during a
// classifier outage; after the last the ticket pauses classifier-outage.
var classifierResendDelays = []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute}

// ClassifierResendDelayEnv replaces every re-send delay with one Go duration:
// the fixture's knob, since seven minutes is out of reach of a browser flow.
const ClassifierResendDelayEnv = "GX_CLASSIFIER_RESEND_DELAY"

// classifierResendDelay is the wait before re-send number i (from zero).
func classifierResendDelay(i int) time.Duration {
	if d, err := time.ParseDuration(os.Getenv(ClassifierResendDelayEnv)); err == nil && d >= 0 {
		return d
	}
	return classifierResendDelays[i]
}

const classifierResendText = "continue"

// classifierOutage reports whether a Claude transcript ends in "no verdict"
// tool errors. Codex has no auto-mode classifier.
func classifierOutage(d deps.Deps, p supervise.LaunchParams, s agentrunner.Session) bool {
	if p.Agent != agent.AgentClaude || d.ReadClassifierOutage == nil {
		return false
	}
	status, err := d.Runner.Status(s)
	if err != nil || status.SessionID == "" {
		return false
	}
	n, err := d.ReadClassifierOutage(p.SessionCwd, status.SessionID)
	return err == nil && n > 0
}

// RelaunchRequest is the wait's answer to a pane that stopped taking keys: the
// caller stops the session and launches a fresh one. Err is the hung-pane error.
type RelaunchRequest struct{ Err error }

func (e *RelaunchRequest) Error() string { return e.Err.Error() }
func (e *RelaunchRequest) Unwrap() error { return e.Err }

// nudgeIfStalled waits out the stall delay, then types the stall nudge into an
// agent that is still idle with no open question and no finished report.
// again tells the caller to wait for the agent to settle once more: after the
// nudge, or because the agent went back to work during the delay.
func nudgeIfStalled(d deps.Deps, in *supervise.PersonInput, o OneIteration, w IterationWorktree, s agentrunner.Session, until []agentrunner.State, p supervise.LaunchParams, sessionID string) (nudged, again bool, err error) {
	if reported, err := supervise.AgentReported(o.Ticket.Path); err != nil || reported {
		return false, false, err
	}
	in.Sleep(d, o.StallNudgeDelay)
	// The agent may have asked or finished during the delay.
	if reported, err := supervise.AgentReported(o.Ticket.Path); err != nil || reported {
		return false, false, err
	}
	if _, err := d.Runner.Wait(s, until, supervise.FinishConfirmMs*time.Millisecond); err != nil {
		if errors.Is(err, agentrunner.ErrTimeout) {
			return false, true, nil
		}
		return false, false, err
	}
	// A task started during the delay is live: back to the finish wait, which
	// holds on it, instead of typing into an agent that is not stalled.
	if supervise.BackgroundTaskLive(d, p, sessionID) {
		return false, true, nil
	}
	// A limit can land during the stall delay: the agent is idle because it is
	// limited, not stalled. Back to the wait loop, which holds on it.
	if _, limited, _, _ := supervise.RunnerRateLimit(d, p); limited {
		return false, true, nil
	}
	text := stallNudgeText(d, o, w, s)
	err = d.Runner.Prompt(s, text)
	// A hung pane matches ErrInputNotEmpty too, but a retry types into the
	// same dead pane: only a fresh session helps.
	if _, hung := errors.AsType[*claudeui.HungPaneError](err); hung {
		return false, false, &RelaunchRequest{Err: err}
	}
	// A not-delivered prompt started no turn, so one retry cannot double-send.
	if errors.Is(err, agentrunner.ErrNotDelivered) && errors.Is(err, claudeui.ErrInputNotEmpty) {
		logNudgeFailure(o, w, 1, "stall nudge retried", err)
		err = d.Runner.Prompt(s, text)
	}
	if err != nil {
		// A refusal means the agent went back to work after the wait: skip the nudge.
		if errors.Is(err, agentrunner.ErrNotReady) {
			if st, statusErr := d.Runner.Status(s); statusErr == nil && st.State == agentrunner.StateWorking {
				return false, true, nil
			}
		}
		if claudeui.ScreenOf(err) != "" {
			logNudgeFailure(o, w, 0, "stall nudge failed", err)
		}
		return false, false, fmt.Errorf("stall nudge for %s: %w", w.Label, err)
	}
	err = runlog.AppendEvent(o.ScratchDir, o.Epic, runlog.Event{
		Type: string(events.StallNudged), Ticket: o.Ticket.Identifier, Label: w.Label, Text: text,
	})
	return true, true, err
}

// logNudgeFailure records a stall nudge that did not land, with its pane when
// err carries one.
func logNudgeFailure(o OneIteration, w IterationWorktree, attempt int, what string, err error) {
	_ = runlog.AppendEvent(o.ScratchDir, o.Epic, runlog.Event{
		Type: string(events.PromptNudged), Ticket: o.Ticket.Identifier, Label: w.Label, Attempt: attempt,
		Reason: what + ": " + err.Error(), Screen: claudeui.ScreenOf(err),
	})
}

// stallNudgeText is the launch prompt again for a session whose first person
// record is not the launch prompt (it never got its task), else the idle
// nudge. A Codex session with no rollout never got its task either, so it is
// never given the idle nudge; for Claude an unreadable or missing transcript
// keeps the idle text.
func stallNudgeText(d deps.Deps, o OneIteration, w IterationWorktree, s agentrunner.Session) string {
	if d.ReadLaunchRecorded == nil {
		return idleNudgeText(o)
	}
	status, err := d.Runner.Status(s)
	if err != nil || status.SessionID == "" {
		return idleNudgeText(o)
	}
	launch := agentskill.SkillPrompt(o.Agent, agentskill.LaunchSkill(o.Ticket, agent.DefaultWorkerSkill), ticketAddress(o.Ticket))
	recorded, known, err := d.ReadLaunchRecorded(o.Agent, w.Path, status.SessionID, launch)
	if err != nil || recorded || (!known && o.Agent != agent.AgentCodex) {
		return idleNudgeText(o)
	}
	return launch
}

// idleNudgeText is the nudge for a session that has its task. The answered text
// goes out once per answer: after any stall nudge the agent counts as having
// acted on it. A ticket log with no question (or none readable) falls back to
// the run log: an ask there with no asking status left has been answered.
func idleNudgeText(o OneIteration) string {
	run, _, err := runlog.ReadEvents(o.ScratchDir, o.Epic)
	if err != nil {
		run = nil
	}
	run = slices.DeleteFunc(run, func(ev runlog.Event) bool { return ev.Ticket != o.Ticket.Identifier })
	var answeredAt time.Time
	evs, err := ticketlog.ReadLog(o.Ticket.Path)
	if rounds := ticketlog.Rounds(evs); err != nil || len(rounds) == 0 {
		answeredAt = askedInRun(run)
	} else if ticketlog.AnsweredLatest(evs) {
		answeredAt = rounds[len(rounds)-1].End.TS
	}
	nudgedSince := slices.ContainsFunc(run, func(ev runlog.Event) bool {
		return ev.Type == string(events.StallNudged) && ev.Time.After(answeredAt)
	})
	if answeredAt.IsZero() || nudgedSince {
		return startprompt.StallNudgeText
	}
	return startprompt.AnsweredNudgeText
}

// askedInRun is when the ticket's agent last asked since its latest launch or
// resume, per the ticket's run-log events; zero when it did not.
func askedInRun(run []runlog.Event) time.Time {
	var at time.Time
	for _, ev := range run {
		switch events.Type(ev.Type) {
		case events.IterationStarted, events.Resumed:
			at = time.Time{}
		case events.Paused:
			if events.Kind(ev.Kind) == events.SelfReported {
				at = ev.Time
			}
		}
	}
	return at
}

// mergeBuilt merges a built iteration that was waiting on the merge queue.
func mergeBuilt(d deps.Deps, p iterationParams, built *builtAwaitingMergeError) error {
	lp := mergeQueueParams{
		WritableDirectories: p.WritableDirectories,
		CodexPassEnv:        p.CodexPassEnv,
		WorkspaceID:         p.WorkspaceID, RepoDir: p.RepoDir, WorktreeDir: p.WorktreeDir,
		FeatureWorktree: p.FeatureWorktree, FeatureBranch: p.FeatureBranch, Agent: p.Agent,
		Model: p.Model, Effort: p.Effort, Skill: p.Skill, ScratchDir: p.ScratchDir,
		SmartZone: p.SmartZone, Gate: p.Gate, Sink: p.Sink, onLoginHold: p.onLoginHold, stopped: p.stopped, resumeHold: p.resumeHold,
	}
	r := mergeOne(d, lp, built.job)
	// A held merge lock is routine (another merging, a person's conflict
	// resolution), so retry instead of failing the finish.
	logged := false
	// A failure here has already failed the mergeOne above.
	lockDir, _ := mergeLockDirFor(d, p.ScratchDir, p.FeatureBranch)
	for waited := time.Duration(0); r.mergeDeferred && waited < mergeDeferCap; {
		if !logged {
			logged = true
			logMergeDeferred(d, p, r.dirty)
		}
		d.Sleep(mergeDeferRetryInterval)
		// A blocking login counts too: the holder may be waiting to start its
		// conflict agent.
		blocked := d.ClaudeLogin != nil && d.ClaudeLogin.Snapshot().Blocking
		if _, held := loginHeldMergeLocks.Load(lockDir); !held && !blocked {
			waited += mergeDeferRetryInterval
		}
		r = mergeOne(d, lp, built.job)
	}
	switch {
	case r.err != nil:
		return r.err
	case r.mergeDeferred:
		holder := r.holder
		if holder == "" {
			holder = "another ticket"
		}
		why, next := holder+" holds the feature worktree", "Use Merge again."
		// The marker goes first: a conflicted pick also leaves the worktree dirty.
		if pending := pendingMergeConflict(p.ScratchDir, lockDir); pending != "" {
			why = pending
		} else if r.dirty != "" {
			why, next = r.dirty, "Commit or discard them, then merge again with `gx server tickets merge`."
		}
		reason := "merge waited too long: " + why + "." +
			"\nThe iteration branch " + built.job.branch +
			" is intact. " + next
		_, err := ticketops.PauseTicket(p.Sink, ticketops.PauseRequest{
			ScratchDir: p.ScratchDir, EpicName: p.FeatureBranch, Ticket: p.Ticket.Identifier, Path: p.Ticket.Path,
			Type: events.Paused, Kind: events.MergeConflict, Reason: reason,
			Repair: schema.FaultState{Label: worktree.IterationLabel(p.FeatureBranch, p.Ticket.Identifier), Branch: built.job.branch, Worktree: built.job.path},
			Event:  p.agentEvent(built.job.pane, built.job.sessionID, built.job.path),
		})
		return err
	case r.pausedOnChild:
		// The child's own pause says why it failed; the parent would otherwise
		// stay claimed with nobody told. Its iteration branch is durable, so a
		// person (or recovery) can merge it again.
		left := "The cherry-pick was rolled back"
		if r.pickKept {
			left = "Nothing was rolled back, so check " + p.FeatureBranch + " first"
		}
		reason := "merge conflict not resolved: " + r.childReason +
			"\n" + left + "; the iteration branch " + built.job.branch +
			" is intact. Use Merge again, or Already merged if its change is on " + p.FeatureBranch + " already."
		_, err := ticketops.PauseTicket(p.Sink, ticketops.PauseRequest{
			ScratchDir: p.ScratchDir, EpicName: p.FeatureBranch, Ticket: p.Ticket.Identifier, Path: p.Ticket.Path,
			Type: events.Paused, Kind: events.MergeConflict, Reason: reason,
			Repair: schema.FaultState{Label: worktree.IterationLabel(p.FeatureBranch, p.Ticket.Identifier), Branch: built.job.branch, Worktree: built.job.path},
			Event:  p.agentEvent(built.job.pane, built.job.sessionID, built.job.path),
		})
		return err
	}
	return nil
}
