package prompt_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
)

// actionWatchSettle holds a status long enough for the Action's own watch,
// which samples on a ticker, to see it.
const actionWatchSettle = 200 * time.Millisecond

// Large: the next step could be sent before the turn ends, which needs the live server and a pane.
func TestRunAction_SendsEachPromptAfterWorkingThenIdle(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := startFakeSession(t)
	idleWithAction(ctx, t, h, evs, id, conv, "first-step", "second-step")

	res, err := h.Client.Sessions.RunAction(ctx, id)
	if err != nil || res.Refused || res.Session == nil {
		t.Fatalf("run action = %+v, %v", res, err)
	}
	if res.Session.Actionable.Reason != "" {
		t.Errorf("actionable = %+v after a run, want none", res.Session.Actionable)
	}
	if _, ok := readMeta(t, h, id)["actionable"]; ok {
		t.Error("actionable still saved after a run")
	}

	c := waitForHolder(t, filepath.Join(h.SessionsDir, id))
	waitForScreen(t, c, "first-step")
	report(t, conv, agentfake.Control{State: "working"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
	// Negative wait: the Action's own watch samples on a ticker, so give it
	// time to wrongly send the second prompt.
	time.Sleep(actionWatchSettle)
	if screenHas(t, c, "second-step") {
		t.Fatal("second prompt sent while the first was working")
	}
	report(t, conv, agentfake.Control{State: "done"})
	waitForScreen(t, c, "second-step")
}

// Large: a step that never starts could let the next step be sent, which needs the live server and a pane.
func TestRunAction_StepThatNeverWorksStopsTheRest(t *testing.T) {
	t.Parallel()
	const timeout = 200 * time.Millisecond
	h, ctx, evs, id, conv := startFakeSessionWith(t, wire.CreateSessionRequest{}, func(c *server.Config) { c.ActionStepStartTimeout = timeout })
	idleWithAction(ctx, t, h, evs, id, conv, "first-step", "second-step")

	if res, err := h.Client.Sessions.RunAction(ctx, id); err != nil || res.Refused {
		t.Fatalf("run action = %+v, %v", res, err)
	}
	c := waitForHolder(t, filepath.Join(h.SessionsDir, id))
	waitForScreen(t, c, "first-step")
	raised := waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Actionable.GxRaised })
	if want := "Action failed: step 0: timed out waiting for agent to start"; raised.Actionable.Reason != want {
		t.Errorf("reason = %q, want %q", raised.Actionable.Reason, want)
	}
	if got := raised.Actionable.Action; len(got) != 2 || got[0] != "first-step" || got[1] != "second-step" {
		t.Errorf("action = %q, want both unsent steps", got)
	}
	report(t, conv, agentfake.Control{State: "working"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
	report(t, conv, agentfake.Control{State: "done"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
	// Negative wait: a few step timeouts for a wrong send to show up.
	time.Sleep(3 * timeout)
	if screenHas(t, c, "second-step") {
		t.Error("second prompt sent after the first never went working")
	}
}

// startInputSession is startFakeSessionWith on a fake program with an input
// box, so a slash step has a real input to check.
func startInputSession(t *testing.T, settle time.Duration) (*servertest.Harness, context.Context, <-chan wire.Event, string, string) {
	t.Helper()
	return startFakeSessionWith(t, wire.CreateSessionRequest{}, servertest.WithEnv(agentfake.ProgramInputEnv+"=1"), func(c *server.Config) {
		c.ActionStepStartTimeout = time.Minute
		c.ActionSlashSettle = settle
	})
}

func TestRunAction_SlashStepEndsOnNewConversationWithoutWaiting(t *testing.T) {
	t.Parallel()
	// A settle window far past the test's own deadline: only the new
	// conversation id can end the first step in time.
	h, ctx, evs, id, conv := startInputSession(t, time.Minute)
	idleWithAction(ctx, t, h, evs, id, conv, agentfake.ProgramClearCommand, "next-step")

	if res, err := h.Client.Sessions.RunAction(ctx, id); err != nil || res.Refused {
		t.Fatalf("run action = %+v, %v", res, err)
	}
	waitForSubmitted(t, conv, "\"/clear\"\n\"next-step\"\n")
}

func TestRunAction_LocalSlashStepEndsOnSettleWithoutAnotherEnter(t *testing.T) {
	t.Parallel()
	const settle = 200 * time.Millisecond
	h, ctx, evs, id, conv := startInputSession(t, settle)
	idleWithAction(ctx, t, h, evs, id, conv, "/local", "next-step")

	if res, err := h.Client.Sessions.RunAction(ctx, id); err != nil || res.Refused {
		t.Fatalf("run action = %+v, %v", res, err)
	}
	waitForSubmitted(t, conv, "\"/local\"\n\"next-step\"\n")
}

// Large: a swallowed Enter on a slash step could get no Enter or two, which needs the live server and a pane.
func TestRunAction_SwallowedEnterOnSlashStepGetsOneEnter(t *testing.T) {
	t.Parallel()
	const settle = 200 * time.Millisecond
	h, ctx, evs, id, conv := startInputSession(t, settle)
	idleWithAction(ctx, t, h, evs, id, conv, "/local")
	if err := agentfake.SendProgramControl(conv, agentfake.Control{Action: agentfake.ActionSwallowEnter}); err != nil {
		t.Fatal(err)
	}

	if res, err := h.Client.Sessions.RunAction(ctx, id); err != nil || res.Refused {
		t.Fatalf("run action = %+v, %v", res, err)
	}
	waitForSubmitted(t, conv, "\"/local\"\n")
	// Negative wait: a second Enter would come within a few settle windows.
	time.Sleep(3 * settle)
	if got := submitted(t, conv); got != "\"/local\"\n" {
		t.Errorf("submitted = %q, want exactly one submission", got)
	}
}

func TestRunAction_RealPromptStepStillNeedsATurn(t *testing.T) {
	t.Parallel()
	const settle = 100 * time.Millisecond
	h, ctx, evs, id, conv := startInputSession(t, settle)
	idleWithAction(ctx, t, h, evs, id, conv, "real-prompt", "next-step")

	if res, err := h.Client.Sessions.RunAction(ctx, id); err != nil || res.Refused {
		t.Fatalf("run action = %+v, %v", res, err)
	}
	waitForSubmitted(t, conv, "\"real-prompt\"\n")
	// Negative wait: the next step must stay held well past the settle window.
	time.Sleep(5 * settle)
	if got := submitted(t, conv); got != "\"real-prompt\"\n" {
		t.Errorf("submitted = %q, want the next step held until a turn", got)
	}
	report(t, conv, agentfake.Control{State: "working"})
	time.Sleep(actionWatchSettle) // negative wait: the Action's watch only samples on a ticker; no event shows it saw Working
	report(t, conv, agentfake.Control{State: "done"})
	waitForSubmitted(t, conv, "\"real-prompt\"\n\"next-step\"\n")
}

// Large: a blocked step could let the next step be sent after it ends, which needs the live server and a pane.
func TestRunAction_BlockedStepStopsTheRest(t *testing.T) {
	t.Parallel()
	// The start timeout must not fire before the test reports working, however
	// loaded the machine is; only the blocked state may stop the Action here.
	h, ctx, evs, id, conv := startFakeSessionWith(t, wire.CreateSessionRequest{}, func(c *server.Config) { c.ActionStepStartTimeout = time.Minute })
	idleWithAction(ctx, t, h, evs, id, conv, "first-step", "second-step")

	if res, err := h.Client.Sessions.RunAction(ctx, id); err != nil || res.Refused {
		t.Fatalf("run action = %+v, %v", res, err)
	}
	c := waitForHolder(t, filepath.Join(h.SessionsDir, id))
	waitForScreen(t, c, "first-step")
	report(t, conv, agentfake.Control{State: "working"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
	report(t, conv, agentfake.Control{State: "blocked", Kind: "permission", Message: "run ls?"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionBlocked })
	time.Sleep(actionWatchSettle) // negative wait: the Action's watch only samples on a ticker; no event shows it saw Blocked
	report(t, conv, agentfake.Control{State: "done"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
	// Negative wait: a few watch samples for a wrong send to show up.
	time.Sleep(3 * actionWatchSettle)
	if screenHas(t, c, "second-step") {
		t.Error("second prompt sent after the first went blocked")
	}
	if a := readMeta(t, h, id)["actionable"]; a != nil {
		t.Errorf("actionable = %v after a blocked step, want none", a)
	}
}

func TestRunAction_RefusedWhileWorkingKeepsActionable(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := startFakeSession(t)
	idleWithAction(ctx, t, h, evs, id, conv, "/review")
	report(t, conv, agentfake.Control{State: "working"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })

	res, err := h.Client.Sessions.RunAction(ctx, id)
	if err != nil || !res.Refused || res.Reason != wire.ReasonSessionNotIdle {
		t.Errorf("run while working = %+v, %v; want refused %s", res, err, wire.ReasonSessionNotIdle)
	}
	if saved, _ := readMeta(t, h, id)["actionable"].(map[string]any); saved["reason"] != "ready" {
		t.Errorf("saved actionable = %v, want it kept", saved)
	}
}

func TestRunAction_RefusedWithNoAction(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := startFakeSession(t)
	report(t, conv, agentfake.Control{State: "idle"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
	if res, err := h.Client.Sessions.RunAction(ctx, id); err != nil || !res.Refused || res.Reason != wire.ReasonSessionNoAction {
		t.Errorf("run with no actionable = %+v, %v; want refused %s", res, err, wire.ReasonSessionNoAction)
	}

	if res, err := h.Client.Sessions.MarkActionable(ctx, wire.MarkActionableRequest{ID: id, Reason: "ready"}); err != nil || res.Refused {
		t.Fatalf("mark actionable = %+v, %v", res, err)
	}
	if res, err := h.Client.Sessions.RunAction(ctx, id); err != nil || !res.Refused || res.Reason != wire.ReasonSessionNoAction {
		t.Errorf("run with no action = %+v, %v; want refused %s", res, err, wire.ReasonSessionNoAction)
	}
	if saved, _ := readMeta(t, h, id)["actionable"].(map[string]any); saved["reason"] != "ready" {
		t.Errorf("saved actionable = %v, want it kept", saved)
	}
}

// A turn that leaves a background task running ends Working with Background,
// which never turns Idle: the steps must not wait for Idle.
func TestRunAction_RunsWhileABackgroundTaskRuns(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := startInputSession(t, time.Minute)
	report(t, conv, agentfake.Control{State: "background"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.Background })
	if res, err := h.Client.Sessions.MarkActionable(ctx, wire.MarkActionableRequest{ID: id, Reason: "ready", Action: []string{agentfake.ProgramClearCommand, "next-step"}}); err != nil || res.Refused {
		t.Fatalf("mark actionable = %+v, %v", res, err)
	}

	if res, err := h.Client.Sessions.RunAction(ctx, id); err != nil || res.Refused {
		t.Fatalf("run action = %+v, %v", res, err)
	}
	waitForSubmitted(t, conv, "\"/clear\"\n\"next-step\"\n")
}

// blockedChat is an Idle plain chat turned Blocked.
func blockedChat(t *testing.T, f promptFixture) (id, conv string) {
	t.Helper()
	id, conv = plainChat(t, f, "old")
	report(t, conv, agentfake.Control{State: "blocked", Kind: "permission", Message: "run ls?"})
	waitForSession(f.ctx, t, f.h, f.evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionBlocked })
	return id, conv
}

func TestRenameHold_BlockedClosingIntoWorkingOrIdleTypesTheLatestName(t *testing.T) {
	t.Parallel()
	for state, want := range map[string]string{"working": wire.SessionWorking, "idle": wire.SessionIdle} {
		t.Run(state, func(t *testing.T) {
			f := startPromptSession(t)
			id, conv := blockedChat(t, f)
			f.rename(t, id, "first")
			if res := f.rename(t, id, "second"); res.Session == nil || res.Session.Name != "second" {
				t.Fatalf("rename = %+v, want the gx name set at once", res)
			}
			report(t, conv, agentfake.Control{State: state})
			waitForSession(f.ctx, t, f.h, f.evs, id, func(s wire.SessionInfo) bool { return s.Status.State == want })
			waitForSubmitted(t, conv, "\"/rename second\"\n")
		})
	}
}

func TestRenameHold_DroppedWhenBlockedClosesIntoRateLimited(t *testing.T) {
	t.Parallel()
	f := startPromptSession(t)
	id, conv := blockedChat(t, f)
	f.rename(t, id, "new name")
	report(t, conv, agentfake.Control{State: "ratelimited"})
	waitForSession(f.ctx, t, f.h, f.evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionRateLimited })
	// The hold's own watch only gets the latest status: Idle sent before it saw
	// Rate-limited would hide that state from it.
	servertest.Await(t, func() bool { return strings.Contains(f.h.LogTail(200), "held rename dropped") })
	report(t, conv, agentfake.Control{State: "idle"})
	waitForSession(f.ctx, t, f.h, f.evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
	time.Sleep(2 * actionWatchSettle) // negative wait: a release would type within this window
	if got := submitted(t, conv); got != "" {
		t.Errorf("submitted = %q, want the held command dropped", got)
	}
}

func TestRenameHold_ANewPopupKeepsTheHold(t *testing.T) {
	t.Parallel()
	f := startPromptSession(t)
	id, conv := blockedChat(t, f)
	f.rename(t, id, "new name")
	report(t, conv, agentfake.Control{State: "blocked", Kind: "permission", Message: "run pwd?"})
	waitForSession(f.ctx, t, f.h, f.evs, id, func(s wire.SessionInfo) bool { return s.Status.Message == "run pwd?" })
	report(t, conv, agentfake.Control{State: "working"})
	waitForSession(f.ctx, t, f.h, f.evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
	waitForSubmitted(t, conv, "\"/rename new name\"\n")
}
