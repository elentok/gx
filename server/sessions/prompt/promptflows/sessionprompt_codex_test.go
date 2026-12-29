package promptflows_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/codex"
)

// The fake's daemon dialog passes only on digit 1, so reaching Idle (which the
// helper waits for) proves startup sent it.
func TestSessionPrompt_CodexDaemonDialogIsAnsweredAtStartup(t *testing.T) {
	t.Parallel()
	startCodexPromptSession(t, codex.CodexDaemonEnv+"=1")
}

func TestActionDeliver_CodexNewKeepsTheWorktree(t *testing.T) {
	t.Parallel()
	f := startCodexPromptSession(t, codex.CodexWorktreePickerEnv+"=1")
	steps := []string{"/new", "$gx-x next step"}
	if res, err := f.h.Client.Sessions.MarkActionable(f.ctx, wire.MarkActionableRequest{ID: f.id, Reason: "ready", Action: steps}); err != nil || res.Refused {
		t.Fatalf("mark actionable = %+v, %v", res, err)
	}
	if res, err := f.h.Client.Sessions.RunAction(f.ctx, f.id); err != nil || res.Refused {
		t.Fatalf("run action = %+v, %v", res, err)
	}
	want := strconv.Quote(steps[0]) + "\n" + strconv.Quote(steps[1]) + "\n"
	waitForSubmitted(t, f.conv, want)
}

// startCodexPromptSession runs a session on the fake Codex, Idle, with extraEnv
// added to the env it runs in. The conversation id is per test: the fake's
// control FIFO is keyed by it, so parallel tests sharing one id would steal
// each other's controls.
func startCodexPromptSession(t *testing.T, extraEnv ...string) promptFixture {
	t.Helper()
	return fromPrompt(rigs.StartCodexPromptSessionWithGrace(t, longPromptGrace, extraEnv...))
}

func TestSessionPrompt_CodexIsRefusedWhileWorkingAndTypedAtIdle(t *testing.T) {
	t.Parallel()
	f := startCodexPromptSession(t)
	if res := f.prompt(t, "line one\nline two"); res.Refused {
		t.Fatalf("prompt at idle = %+v", res)
	}
	waitForSubmitted(t, f.conv, strconv.Quote("line one\nline two")+"\n")
	waitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
	if res := f.prompt(t, "again"); !res.Refused || res.Reason != wire.ReasonSessionNotIdle {
		t.Fatalf("prompt while working = %+v, want %s", res, wire.ReasonSessionNotIdle)
	}
}

// Large: Codex could get the text before its image pastes; only a fake Codex on a real pty turns the pasted paths into chips and shows the order.
func TestSessionPrompt_CodexPastesImagesBeforeTheText(t *testing.T) {
	t.Parallel()
	f := startCodexPromptSession(t)
	ids, paths := f.upload(t, 2)
	if res := f.promptImages(t, "see these", ids...); res.Refused {
		t.Fatalf("prompt = %+v", res)
	}
	// The fake Codex turns each pasted path into an "[Image #N] " chip (with its
	// own trailing space), then the server's separator and the text follow; the
	// order is what this case pins. Its turn starts late, so the nudge may
	// submit the same prompt again.
	chips := ""
	for i := range paths {
		chips += "[Image #" + strconv.Itoa(i+1) + "] "
	}
	want := strconv.Quote(chips+" see these") + "\n"
	if !servertest.Poll(10*time.Second, func() bool { return strings.HasPrefix(submitted(t, f.conv), want) }) {
		t.Fatalf("submitted = %q, want it to start with %q", submitted(t, f.conv), want)
	}
}

func TestSessionPrompt_CodexSkillTextKeepsTheNudgePath(t *testing.T) {
	t.Parallel()
	f := startCodexPromptSession(t)
	if res := f.prompt(t, "$gx-x do it"); res.Refused {
		t.Fatalf("prompt = %+v", res)
	}
	waitForSubmitted(t, f.conv, strconv.Quote("$gx-x do it")+"\n")
	waitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
}

// A Codex turn that leaves a background terminal reaches the snapshot as
// Working with Background (the Agents row shows +bg from that), and it takes a
// prompt.
func TestSessionPrompt_CodexBackgroundAgentIsMarkedAndTakesAPrompt(t *testing.T) {
	t.Parallel()
	f := startCodexPromptSession(t)
	if res := f.prompt(t, "start it"); res.Refused {
		t.Fatalf("prompt at idle = %+v", res)
	}
	waitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
	for _, c := range []agentfake.Control{
		{Action: agentfake.ActionBackground, Running: true},
		{Action: agentfake.ActionFinish},
	} {
		if err := agentfake.SendProgramControl(f.conv, c); err != nil {
			t.Fatal(err)
		}
	}
	s := waitForSession(f.ctx, t, f.h, f.evs, f.id, func(s wire.SessionInfo) bool { return s.Status.Background })
	if s.Status.State != wire.SessionWorking {
		t.Errorf("state = %s, want working with the background mark", s.Status.State)
	}
	if res := f.prompt(t, "and then"); res.Refused {
		t.Fatalf("prompt to a background agent = %+v", res)
	}
}
