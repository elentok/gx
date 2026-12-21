// Package startprompt launches an agent and sends its first prompt.
package startprompt

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/agentrunner/claudeui"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/supervise"
)

// StallNudgeText is the fixed text of the stall nudge.
const StallNudgeText = "If you are waiting for a person's reply, run `gx tickets ask` now. Otherwise continue."

// AnsweredNudgeText replaces StallNudgeText once the latest question has an
// answer, which the generic text would read as a missing ask.
const AnsweredNudgeText = "The person answered; continue."

// LaunchFailure carries the events kind of a failed launch up to the loop's
// catch-all pause, so the pause event matches the launch-failed events.
type LaunchFailure struct {
	Kind events.Kind
	Err  error
}

func (e *LaunchFailure) Error() string { return e.Err.Error() }
func (e *LaunchFailure) Unwrap() error { return e.Err }

// LaunchFailureKind is the events kind of a launch failure in err's chain,
// for a caller that pauses the ticket itself.
func LaunchFailureKind(err error) (events.Kind, bool) {
	var lf *LaunchFailure
	if errors.As(err, &lf) {
		return lf.Kind, true
	}
	return "", false
}

// Hooks are StartAndPrompt's observers; every one is optional.
type Hooks struct {
	// OnFail is called for every failed attempt, to log launch-failed.
	OnFail func(attempt int, kind events.Kind, err error)
	// OnNudge is called for every nudge decision the runner made on the prompt.
	OnNudge func(attempt int, decision string)
	// OnStarted is called on every attempt once Start returns and before the
	// prompt is sent.
	OnStarted func()
	// OnRetry is called after a failed attempt, before the next one starts.
	OnRetry func()
	// RefreshSkills reinstalls the skills after the two attempts ended with an
	// unknown-skill error; nil means no refresh and no retry. The launcher fills
	// it, since this package sits below cmd/skills.
	RefreshSkills func() error
	// OnRefresh is called with the refresh result. A nil error means one more
	// start follows.
	OnRefresh func(err error)
}

// LogRefresh writes the events for a launch's skill refresh through write: a
// skills-refreshed one, then a launch-retried one when the refresh worked. Both
// launch sites call it from their OnRefresh hook; write adds the ticket.
func LogRefresh(label string, refreshErr error, write func(runlog.Event)) {
	ev := runlog.Event{Type: string(events.SkillsRefreshed), Label: label}
	if refreshErr != nil {
		ev.Reason = refreshErr.Error()
	}
	write(ev)
	if refreshErr == nil {
		write(runlog.Event{Type: string(events.LaunchRetried), Label: label})
	}
}

// StartAndPrompt starts a session and sends its initial prompt. A prompt the
// agent never picks up (ErrNotDelivered) points at a bad session rather than a
// slow agent, so it gets exactly one fresh session before pausing as
// agent_prompt_stalled. Any other prompt error (e.g. ErrNotReady on a blocked
// agent) returns with the session still live, for the blocked-pane pause.
//
// A label already live before Start means Start adopted our own earlier
// session (e.g. a second gx process racing the same ticket): that one is
// returned unprompted with Adopted set, since it may be mid-turn. A caller
// that must never adopt a holder of the label (the server's launch, ADR 0039)
// sets opts.NoAdopt.
func StartAndPrompt(ctx context.Context, r agentrunner.Runner, opts agentrunner.StartOptions, prompt string, hooks Hooks) (Launched, error) {
	fail := func(attempt int, kind events.Kind, err error) {
		if hooks.OnFail != nil {
			hooks.OnFail(attempt, kind, err)
		}
	}
	_, adopted, err := r.Find(opts.Label)
	if err != nil {
		// Not fatal: Start still runs, it just can't be an adoption.
		log.Printf("looking up %s before start: %v", opts.Label, err)
	}
	hungPanes := 0
	vimRelaunched := false
	refreshed := false
	if opts.PromptInArgs {
		opts.Prompt = prompt
	}
	for attempt, retry := 1, false; ; attempt, retry = attempt+1, true {
		if retry && hooks.OnRetry != nil {
			hooks.OnRetry()
		}
		s, err := r.Start(opts)
		if err != nil {
			kind := events.IterationError
			if errors.Is(err, agentrunner.ErrLabelTaken) {
				kind = events.AgentNameTaken
			}
			err = withDoctorHint(fmt.Errorf("starting %s: %w", opts.Label, err))
			fail(attempt, kind, err)
			return Launched{}, &LaunchFailure{Kind: kind, Err: err}
		}
		if adopted {
			return Launched{Session: s, Adopted: true}, nil
		}
		if hooks.OnStarted != nil {
			hooks.OnStarted()
		}
		status, err := r.Status(s)
		if err != nil {
			log.Printf("reading %s status before initial prompt: %v", opts.Label, err)
		}
		onNudge := func(decision string) {
			if hooks.OnNudge != nil {
				hooks.OnNudge(attempt, decision)
			}
		}
		err = agentrunner.PromptLaunch(ctx, r, s, prompt, onNudge)
		// A vim footer after the normal-mode override gets one relaunch of its
		// own, outside the attempt count. A second one is logged and the prompt
		// typed anyway, leaving a pane that hangs to the recovery below.
		if _, ok := errors.AsType[*claudeui.VimEditorError](err); ok {
			log.Printf("launching %s: %v", opts.Label, err)
			if vimRelaunched {
				err = agentrunner.PromptLaunch(agentrunner.WithoutVimCheck(ctx), r, s, prompt, onNudge)
			} else {
				vimRelaunched = true
				if err := stopForRelaunch(r, s, opts.Label); err != nil {
					return Launched{}, &LaunchFailure{Kind: events.AgentPromptStalled, Err: fmt.Errorf("%w: %w", agentrunner.ErrNotDelivered, err)}
				}
				attempt--
				continue
			}
		}
		if !errors.Is(err, agentrunner.ErrNotDelivered) {
			return Launched{Session: s, Baseline: status.Turn}, withDoctorHint(err)
		}
		err = fmt.Errorf("sending initial prompt: %w", err)
		fail(attempt, events.AgentPromptStalled, err)
		if _, ok := errors.AsType[*claudeui.HungPaneError](err); ok {
			hungPanes++
		}
		if stopErr := stopForRelaunch(r, s, opts.Label); stopErr != nil {
			err = fmt.Errorf("%w: %w", err, stopErr)
			return Launched{}, &LaunchFailure{Kind: events.AgentPromptStalled, Err: err}
		}
		if attempt >= 2 {
			// gx installs a missing skill itself and starts once more; the
			// refresh runs at most once per launch.
			if errors.Is(err, agentrunner.ErrUnknownSkill) && !refreshed && hooks.RefreshSkills != nil {
				refreshed = true
				rerr := hooks.RefreshSkills()
				if hooks.OnRefresh != nil {
					hooks.OnRefresh(rerr)
				}
				if rerr != nil {
					err = fmt.Errorf("%w; refreshing the skill install failed: %w", err, rerr)
					return Launched{}, &LaunchFailure{Kind: events.AgentPromptStalled, Err: withSkillHint(err, prompt, false)}
				}
				continue
			}
			if hungPanes == 2 {
				err = fmt.Errorf("pane stopped taking keys, twice: %w", err)
			}
			return Launched{}, &LaunchFailure{Kind: events.AgentPromptStalled, Err: withSkillHint(err, prompt, refreshed)}
		}
	}
}

// stopForRelaunch stops s and fails when the label is still live: never a
// second agent beside a live one.
func stopForRelaunch(r agentrunner.Runner, s agentrunner.Session, label string) error {
	if stopErr := r.Stop(s); stopErr != nil {
		log.Printf("stopping undelivered session %s: %v", s.Label, stopErr)
	}
	if _, live, _ := r.Find(label); live {
		return fmt.Errorf("%s is still live after stop, not relaunching", label)
	}
	return nil
}

// withSkillHint names the missing skill and the fix on an unknown-skill
// failure: a missing skill does not appear by itself, so a bare Retry would hit
// the same error. Any other error passes through unchanged.
func withSkillHint(err error, prompt string, refreshed bool) error {
	if !errors.Is(err, agentrunner.ErrUnknownSkill) {
		return err
	}
	skill, _, _ := strings.Cut(prompt, " ")
	if refreshed {
		return fmt.Errorf("the agent does not know the skill %s even after gx refreshed the skill install: fix the install with `gx skills install --force-all`, then Retry: %w", skill, err)
	}
	return fmt.Errorf("the agent does not know the skill %s: install or refresh it with `gx skills install`, then Retry: %w", skill, err)
}

// withDoctorHint points a missing-capability error at the command that
// diagnoses it; any other error, nil included, passes through unchanged.
func withDoctorHint(err error) error {
	if errors.Is(err, agentrunner.ErrMissingCapability) && !strings.Contains(err.Error(), harness.FolderAccessBlock) {
		return fmt.Errorf("%w (run `gx claude doctor`)", err)
	}
	return err
}

// Launched is a session StartAndPrompt started and prompted, or adopted.
type Launched struct {
	agentrunner.Session
	Adopted bool
	// Baseline is the session's Turn before its initial prompt: the
	// stalled-since-launch baseline (see noActivitySinceLaunch). Zero when
	// adopted or unknown.
	Baseline int
}

// PromptedLaunch is the post-prompt half of a launch for a session started
// and prompted through Deps.Runner, with baseline its pre-prompt Turn.
func PromptedLaunch(d deps.Deps, p supervise.LaunchParams, baseline int) (string, error) {
	status, err := d.Runner.Status(p.Session)
	if err != nil {
		log.Printf("reading %s status after initial prompt: %v", p.Label, err)
	}
	// Codex only knows its session id once the first prompt begins.
	sessionID := status.SessionID
	if sessionID == "" {
		sessionID = p.Session.SessionID
	}
	return startedLaunch(d, p, sessionID, baseline)
}

// startedLaunch logs and reports a freshly prompted agent's start, with seq as
// its stalled-since-launch baseline, then waits for it to finish.
func startedLaunch(d deps.Deps, p supervise.LaunchParams, sessionID string, seq int) (string, error) {
	reportStarted(d, p, sessionID, seq)
	return waitLaunched(d, p, sessionID)
}

func reportStarted(d deps.Deps, p supervise.LaunchParams, sessionID string, seq int) {
	p.LogAgentStartEvent(p.StartEvent, sessionID, seq)
	if p.StartEvent != "" {
		p.EventSink().IterationStarted(p.TicketData, p.Label, p.SessionCwd, sessionID, p.Agent, p.Pane)
		supervise.EmitContextOccupancy(d, p.EventSink(), p.Agent, p.Ticket, p.SessionCwd, sessionID)
	}
}

// AdoptedLaunch takes over p.Session, a live session StartAndPrompt adopted
// unprompted. An idle one whose turn hasn't moved past its logged launch
// baseline (see noActivitySinceLaunch) never got its prompt, so it gets it
// now; an idle one that has moved is already finished; anything else is
// waited out.
func AdoptedLaunch(d deps.Deps, p supervise.LaunchParams) (string, error) {
	status, err := d.Runner.Status(p.Session)
	if err != nil {
		return "", fmt.Errorf("reading adopted %s status: %w", p.Label, err)
	}
	sessionID := cmp.Or(status.SessionID, p.Session.SessionID)
	// Seq 0 keeps the original launch's baseline the one noActivitySinceLaunch
	// finds.
	reportStarted(d, p, sessionID, 0)
	if supervise.AlreadyFinished(string(status.State)) {
		if !noActivitySinceLaunch(p.ScratchDir, p.EpicName, sessionID, status.Turn) {
			return sessionID, p.LogLifecycleEvent(p.FinishEvent, sessionID)
		}
		if err := supervise.PromptIdle(d, p, p.Prompt); err != nil {
			return "", fmt.Errorf("sending initial prompt to stalled adopted session: %w", err)
		}
	}
	return waitLaunched(d, p, sessionID)
}

// waitLaunched is WaitForFinish keeping sessionID on a blocked-pane pause,
// whose caller still records the live session.
func waitLaunched(d deps.Deps, p supervise.LaunchParams, sessionID string) (string, error) {
	if err := supervise.WaitForFinish(d, p, sessionID); err != nil {
		if errors.Is(err, supervise.ErrBlockedPanePaused) {
			return sessionID, err
		}
		return "", err
	}
	return sessionID, nil
}

// noActivitySinceLaunch reports whether a pane's current state_change_seq
// still matches the baseline stamped on its own iteration-started event (see
// LogAgentStartEvent), found in the epic's run log by matching agentSession.
// AdoptedLaunch uses it as its "has this session done anything since this
// iteration launched it" check. A missing log, an untracked session, or no
// matching event all fall through to false — the safe default of trusting the
// caller's existing behavior.
func noActivitySinceLaunch(scratchDir, epicName, agentSession string, currentSeq int) bool {
	if agentSession == "" {
		return false
	}
	evs, ok, err := runlog.ReadEvents(scratchDir, epicName)
	if !ok || err != nil {
		return false
	}
	for _, ev := range evs {
		if ev.Type == string(events.IterationStarted) && ev.AgentSession == agentSession && ev.StateChangeSeq != 0 {
			return currentSeq == ev.StateChangeSeq
		}
	}
	return false
}
