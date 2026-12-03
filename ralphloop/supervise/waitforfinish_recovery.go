package supervise

import (
	"errors"
	"fmt"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/ticketops"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
)

// recoverCodexContextExhaustionPoll handles Codex context-exhaustion evidence
// seen during one WaitForFinish poll and returns the poll's new elapsed time.
// The caller always continues its loop afterwards.
//
// paceRetry says whether the poll that saw the evidence returned at once
// (a blocked or idle pane: Wait does not block there), in which case a retry
// sleeps one poll interval and counts it. A timed-out Wait already spent its
// interval, so it passes false.
func recoverCodexContextExhaustionPoll(d deps.Deps, p LaunchParams, sessionID, evidence string, smartZone, elapsedMs int, paceRetry bool) (int, error) {
	retry, err := interruptOrRetry(d, p, sessionID, "Codex context exhaustion")
	if err != nil {
		return elapsedMs, err
	}
	if retry {
		if paceRetry {
			d.Sleep(SmartZonePollMs * time.Millisecond)
			return elapsedMs + SmartZonePollMs, nil
		}
		return elapsedMs, nil
	}
	if err := recoverOrFailCodexContextExhaustion(d, p, sessionID, evidence, smartZone); err != nil {
		return elapsedMs, err
	}
	return 0, nil
}

// PromptIdle sends text to a session its caller expects to be idle. A
// refusal with ErrNotReady means that expectation was stale, so Status is
// re-read: busy (the agent is already working) skips the prompt, since the
// caller goes on to wait for the iteration to finish anyway. Any other state
// returns the original error.
func PromptIdle(d deps.Deps, p LaunchParams, text string) error {
	err := d.Runner.Prompt(p.SessionOrDefault(), text)
	if !errors.Is(err, agentrunner.ErrNotReady) {
		return err
	}
	st, statusErr := d.Runner.Status(p.SessionOrDefault())
	if statusErr != nil {
		return fmt.Errorf("re-reading %s after refused prompt: %w", p.Label, statusErr)
	}
	if st.State == agentrunner.StateWorking {
		return nil
	}
	return err
}

// BlockedDwellMs is the fixed window the server wait loop waits, once, after first
// observing a pane blocked, before DwellThenPauseBlocked's single re-check. A
// momentary block (the agent clearing its own transient prompt) shouldn't
// pause a healthy iteration, but this is a fixed window, not a settle timer:
// a pane that leaves and re-enters the blocked state inside it does not
// restart the wait, and nothing about the pane is observed again until the
// window ends.
const BlockedDwellMs = 15_000

// ErrBlockedPanePaused is the sentinel return for a pane paused on an
// unanswered prompt: not a failure, but a signal to the callers (launchAndPrompt and its callers) to
// end the iteration without running the ordinary finish path (commit check,
// cherry-pick, worktree/tab cleanup) that assumes the agent actually finished
// — this pane's agent is still live, just waiting on a prompt nobody has
// answered yet.
var ErrBlockedPanePaused = errors.New("iteration paused: pane blocked on an unanswered prompt")

// RecheckBlocked is the server wait loop's dwell-and-recheck: it waits out
// BlockedDwellMs, then re-reads the session once via Runner.Status (a peek, not
// another Wait). blocked is true only if it is still blocked and not rate
// limited at that instant.
func RecheckBlocked(d deps.Deps, p LaunchParams) (st agentrunner.Status, blocked bool, err error) {
	d.Sleep(BlockedDwellMs * time.Millisecond)

	st, err = d.Runner.Status(p.SessionOrDefault())
	if err != nil {
		return st, false, fmt.Errorf("rechecking %s for pause: %w", p.Label, err)
	}
	if st.State != agentrunner.StateBlocked {
		return st, false, nil
	}
	// claude can open its usage limit menu just after the limit was first asked
	// for. That is a hold, which the caller's next round starts.
	_, limited, _, _ := RunnerRateLimit(d, p)
	return st, !limited, nil
}

// DwellThenPauseBlocked writes the pane-answered pause if RecheckBlocked still
// finds the session blocked: paused (answer), a reason, and a "## Needs Answer"
// stub, both naming p.Label — the pane is named by its iteration label, never a
// raw pane id, since a label still resolves after a restart or reattach and a
// pane id does not.
// runner names the runner whose block this is, so the reason names the ways to
// answer on it.
//
// No prompt is ever sent to the pane here: typing into a pane sitting on an
// operator's own pending dialog would be the destructive interrupt this path
// exists to avoid.
//
// This whole gate rests on the runner's blocked state: for PTY Claude the pid
// status `waiting`, for headless a pending permission request. That state can
// silently regress on a Claude Code upgrade; `gx claude doctor` checks it.
func DwellThenPauseBlocked(d deps.Deps, p LaunchParams, runner agentrunner.Choice, sessionID string) (reason string, paused bool, err error) {
	st, blocked, err := RecheckBlocked(d, p)
	if err != nil || !blocked {
		return "", false, err
	}

	if st.Error != "" {
		reason = errorPauseReason(p.Label, st.Error)
		pauseBlockedPane(p, sessionID, reason)
		return reason, true, nil
	}

	how := "answer it in the pane"
	if st.BlockedReason != "" {
		how = "answer it with `gx server agents answer`, or in the pane"
	}
	if runner == agentrunner.ChoicePTY {
		how = "press Approve or Deny on the card, press Show screen to type to the agent, press Retry when it has no card, or answer with `gx server agents answer`"
	}
	reason = fmt.Sprintf("%s is blocked on a prompt gx did not send; %s", p.Label, how)
	if st.BlockedReason != "" {
		reason = fmt.Sprintf("%s is blocked on a prompt gx did not send (%s); %s", p.Label, st.BlockedReason, how)
	}
	pauseBlockedPane(p, sessionID, reason)
	return reason, true, nil
}

// errorPauseReason is the pause reason for a turn that ended in an error:
// nothing waits for an answer, so the only way on is Retry.
func errorPauseReason(label, text string) string {
	return fmt.Sprintf("%s hit an error: %s; press Retry to prompt it again", label, text)
}

// PauseBlockedAtOnce is DwellThenPauseBlocked without the dwell, for a headless
// agent whose block st the tracker reported. The reason names the tool and its
// input, with the verb that exits that block: a permission request is answered,
// a bare requires_action (no request to answer) is interrupted.
func PauseBlockedAtOnce(d deps.Deps, p LaunchParams, ticketPath string, st agentrunner.Status) error {
	hint := "interrupt with `gx server agents interrupt`"
	if st.Pending != nil {
		hint = "answer with `gx server agents answer`"
	}
	reason := fmt.Sprintf("%s is blocked: %s; %s", p.Label, st.BlockedReason, hint)
	if st.Error != "" {
		reason = errorPauseReason(p.Label, st.Error)
	}
	pauseBlockedPane(p, RecordLiveSession(d, p.Label, ticketPath), reason)
	return &BlockedPausedError{Reason: reason}
}

// pauseBlockedPane routes a blocked-pane pause through the single pause path,
// keeping the agent context on the event.
func pauseBlockedPane(p LaunchParams, sessionID, reason string) {
	ticketops.PauseTicket(p.EventSink(), ticketops.PauseRequest{
		ScratchDir: p.ScratchDir, EpicName: p.EpicName, Ticket: p.Ticket, Path: p.TicketPath,
		Type: events.Paused, Kind: events.BlockedPane, Reason: reason,
		Event: runlog.Event{Agent: p.Agent, Pane: p.Pane, AgentSession: sessionID, Cwd: p.SessionCwd, LaunchedAt: p.LaunchedAt},
	})
}
