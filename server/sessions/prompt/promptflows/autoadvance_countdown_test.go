package promptflows_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
)

func TestAutoAdvance_RunEndSendsContinueAfterTheCountdown(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"run-end line":       runEndText,
		"error then run-end": "Error: the command failed\n" + runEndText,
	} {
		t.Run(name, func(t *testing.T) {
			f := startHeldAdvancing(t, storeWithMapStep(t, "spec"))
			waitForHolder(t, filepath.Join(f.H.SessionsDir, f.ID))
			writeAssistantMessage(t, f.Path, text)
			endTurn(t, f)
			got := waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.AutoAdvanceAt != nil })
			if got.Actionable.Reason == "" {
				t.Errorf("session = %+v, want a running countdown over a raised Continue", got)
			}
			if b, s := f.H.Banners.Sent(), f.H.Sounds.Played(); len(b) != 0 || len(s) != 0 {
				t.Errorf("banners = %v, sounds = %v at countdown start, want none", b, s)
			}
			if !f.H.Server.Prompt().ReleaseAutoAdvance(f.ID) {
				t.Fatal("no countdown to release")
			}
			waitForSent(t, f, "/clear", "/gx-design proj:map")
			waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.AutoAdvanceAt == nil && s.Actionable.Reason == "" })
		})
	}
}

// Large: a run ending with a background task still running could never send Continue; needs the fake agent's live status reports and a real countdown.
func TestAutoAdvance_RunEndWithBackgroundTaskSendsContinue(t *testing.T) {
	t.Parallel()
	f := startAdvancing(t, storeWithMapStep(t, "spec"))
	waitForHolder(t, filepath.Join(f.H.SessionsDir, f.ID))
	report(t, f.Conv, agentfake.Control{State: "working"})
	waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool {
		return s.Status.State == wire.SessionWorking && !s.Status.Background
	})
	writeAssistantMessage(t, f.Path, runEndText)
	report(t, f.Conv, agentfake.Control{State: "background"})
	waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool {
		return s.Status.Background && s.AutoAdvanceAt != nil
	})
	waitForSent(t, f, "/clear", "/gx-design proj:map")
}

// Large: a waiting question, a Branch or done design or an unfinished turn could still send /clear; needs live run ends and a real countdown window.
func TestAutoAdvance_EndingsThatNeverAdvance(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		step, text string
		// stopped: a finished design's session is stopped, so its holder is gone.
		stopped bool
	}{
		"grilling":   {step: "spec", text: "❓ **Q1** Which store?\n" + runEndText},
		"branch":     {step: "branch", text: runEndText},
		"done":       {step: "done", text: runEndText, stopped: true},
		"no run-end": {step: "spec", text: "Interrupted mid-step."},
	} {
		t.Run(name, func(t *testing.T) {
			if tc.stopped {
				// The server stops a design only on a rescan that sees the step move to
				// done while the session is live. Seeding done would race the first
				// rescan, which can run before the session exists and then never again.
				f := startAdvancing(t, storeWithMapStep(t, "spec"))
				mapMD := filepath.Join(f.H.TicketStore, "proj", "map", "ticket.md")
				if err := os.WriteFile(mapMD, []byte("---\nkind: map\ndesign_step: "+tc.step+"\n---\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := f.H.Client.Tickets.Changed(f.Ctx, "proj:map"); err != nil {
					t.Fatal(err)
				}
				waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
				if got := sessionSnapshot(t, f); got.AutoAdvanceAt != nil {
					t.Errorf("countdown = %v, want none", got.AutoAdvanceAt)
				}
				return
			}
			f := startAdvancing(t, storeWithMapStep(t, tc.step))
			waitForHolder(t, filepath.Join(f.H.SessionsDir, f.ID))
			writeAssistantMessage(t, f.Path, tc.text)
			endTurn(t, f)
			waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
			time.Sleep(2 * countdownDelay) // negative wait: a countdown would start and end within this window
			if sentHas(t, f, "/clear") {
				t.Error("an ending that never advances sent /clear")
			}
			if got := sessionSnapshot(t, f); got.AutoAdvanceAt != nil {
				t.Errorf("countdown = %v, want none", got.AutoAdvanceAt)
			}
		})
	}
}

// Large: a run ending with the switch off or the design held could still send /clear; needs a live run end and a real countdown window.
func TestAutoAdvance_SwitchOffOrHeldDesignStartsNoCountdown(t *testing.T) {
	t.Parallel()
	for name, prevent := range map[string]func(t *testing.T, f *grillingFixture){
		"switch off": func(t *testing.T, f *grillingFixture) {
			if res, err := f.H.Client.Sessions.SetAutoAdvance(f.Ctx, f.ID, false); err != nil || res.Refused {
				t.Fatalf("switch off = %+v, %v", res, err)
			}
		},
		"held design": func(t *testing.T, f *grillingFixture) {
			// Marked directly: holding through the route would exit the session.
			if err := f.H.Server.Workspaces().Hold("proj:map"); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := startAdvancing(t, storeWithMapStep(t, "spec"))
			waitForHolder(t, filepath.Join(f.H.SessionsDir, f.ID))
			prevent(t, f)
			writeAssistantMessage(t, f.Path, runEndText)
			endTurn(t, f)
			got := waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Actionable.Reason != "" })
			time.Sleep(2 * countdownDelay) // negative wait: a countdown would start and end within this window
			if got.AutoAdvanceAt != nil || sentHas(t, f, "/clear") {
				t.Errorf("session = %+v, want no countdown and nothing sent", got)
			}
		})
	}
}

// startCountdown ends a run on a session so its countdown runs over a raised Continue.
func startCountdown(t *testing.T) *grillingFixture {
	t.Helper()
	f := startAdvancing(t, storeWithMapStep(t, "spec"))
	waitForHolder(t, filepath.Join(f.H.SessionsDir, f.ID))
	writeAssistantMessage(t, f.Path, runEndText)
	endTurn(t, f)
	waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.AutoAdvanceAt != nil })
	return f
}

// wantStopped checks that nothing was sent, the run-end Continue still stands
// and exactly one banner told the person.
func wantStopped(t *testing.T, f *grillingFixture) {
	t.Helper()
	// A stopped countdown is gone, so nothing is left that could fire: wait for that, not for the clock.
	servertest.WaitFor(t, 5*time.Second, "the countdown to be gone", func() bool {
		return f.H.Server.Prompt().AutoAdvanceDeadline(f.ID).IsZero()
	})
	time.Sleep(2 * countdownDelay) // negative wait: a countdown still running would end within this window
	if sentHas(t, f, "/clear") {
		t.Error("a stopped countdown still sent /clear")
	}
	got := sessionSnapshot(t, f)
	if got.AutoAdvanceAt != nil || got.Actionable.Reason == "" || len(got.Actionable.Action) == 0 {
		t.Errorf("session = %+v, want no countdown and Continue raised", got)
	}
	if b, s := f.H.Banners.Sent(), f.H.Sounds.Played(); len(b) != 1 || len(s) != 1 {
		t.Errorf("banners = %v, sounds = %v, want one of each", b, s)
	}
}

// Large: pane input, Cancel, a note, Continue or Run could leave the countdown running, so a second send lands later; needs a real pty and a real timer.
func TestAutoAdvance_StopsTheCountdown(t *testing.T) {
	for _, tc := range []struct {
		name string
		stop func(t *testing.T, f *grillingFixture)
		// keepsContinue: the send stops and the run-end Continue stays raised
		// with one banner; otherwise the action itself ends the countdown.
		keepsContinue bool
	}{
		{"Cancel", func(t *testing.T, f *grillingFixture) {
			if res, err := f.H.Client.Sessions.CancelAutoAdvance(f.Ctx, f.ID); err != nil || res.Refused {
				t.Fatalf("cancel = %+v, %v", res, err)
			}
		}, true},
		{"PaneInput", func(t *testing.T, f *grillingFixture) { clearByInput(t, f.H, f.ID) }, true},
		{"PageNote", func(t *testing.T, f *grillingFixture) {
			if res, err := f.H.Client.Sessions.Prompt(f.Ctx, wire.SessionPromptRequest{ID: f.ID, Text: "a note"}); err != nil || res.Refused {
				t.Fatalf("prompt = %+v, %v", res, err)
			}
		}, true},
		{"ManualContinue", func(t *testing.T, f *grillingFixture) {
			if res, err := f.H.Client.Sessions.Prompt(f.Ctx, wire.SessionPromptRequest{ID: f.ID, Continue: true}); err != nil || res.Refused {
				t.Fatalf("continue = %+v, %v", res, err)
			}
		}, false},
		{"RunAction", func(t *testing.T, f *grillingFixture) {
			if res, err := f.H.Client.Sessions.RunAction(f.Ctx, f.ID); err != nil || res.Refused {
				t.Fatalf("run action = %+v, %v", res, err)
			}
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := startCountdown(t)
			tc.stop(t, f)
			if tc.keepsContinue {
				wantStopped(t, f)
				return
			}
			if got := sessionSnapshot(t, f); got.AutoAdvanceAt != nil {
				t.Errorf("countdown = %v, want none", got.AutoAdvanceAt)
			}
		})
	}
}

// Large: switching off mid-countdown could still type /clear into the session; needs the live timer and a fake agent to receive it.
func TestAutoAdvance_SwitchOffDuringTheCountdownStopsTheSend(t *testing.T) {
	t.Parallel()
	f := startCountdown(t)
	if res, err := f.H.Client.Sessions.SetAutoAdvance(f.Ctx, f.ID, false); err != nil || res.Refused {
		t.Fatalf("switch off = %+v, %v", res, err)
	}
	wantStopped(t, f)
}

// Large: a run end with the switch off could banner twice; the second would come from the live server on a real clock.
func TestAutoAdvance_RunEndingWithTheSwitchOffPlaysOneBanner(t *testing.T) {
	t.Parallel()
	f := startAdvancing(t, storeWithMapStep(t, "spec"))
	if res, err := f.H.Client.Sessions.SetAutoAdvance(f.Ctx, f.ID, false); err != nil || res.Refused {
		t.Fatalf("switch off = %+v, %v", res, err)
	}
	writeAssistantMessage(t, f.Path, runEndText)
	endTurn(t, f)
	waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Actionable.Reason != "" })
	servertest.WaitFor(t, 5*time.Second, "the banner", func() bool { return len(f.H.Banners.Sent()) > 0 })
	time.Sleep(countdownDelay) // negative wait: a countdown would end within this window and add a second banner
	if b := f.H.Banners.Sent(); len(b) != 1 {
		t.Errorf("banners = %v, want one", b)
	}
}

// Large: a turn already running when the server restarts could count as a new run end and send /clear; needs a real restart under a live agent.
func TestAutoAdvance_TurnSeenOnlyMidFlightStartsNoCountdown(t *testing.T) {
	t.Parallel()
	f := startAdvancing(t, storeWithMapStep(t, "spec"))
	waitForHolder(t, filepath.Join(f.H.SessionsDir, f.ID))
	writeAssistantMessage(t, f.Path, runEndText)
	report(t, f.Conv, agentfake.Control{State: "working"})
	waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })

	f.H.Restart(t)
	report(t, f.Conv, agentfake.Control{State: "idle"})
	servertest.WaitFor(t, 10*time.Second, "the session to go idle after the restart", func() bool {
		return sessionSnapshot(t, f).Status.State == wire.SessionIdle
	})
	time.Sleep(2 * countdownDelay) // negative wait: a countdown would start and end within this window
	if s := sessionSnapshot(t, f); s.AutoAdvanceAt != nil {
		t.Errorf("countdown = %v for a turn first seen mid-flight, want none", s.AutoAdvanceAt)
	}
	if sentHas(t, f, "/clear") {
		t.Error("a turn first seen mid-flight still sent /clear")
	}
}

// Large: a restart could revive the countdown and send /clear, or lose the raised Continue; needs a real server restart.
func TestAutoAdvance_RestartDropsTheCountdownAndNeverStartsOne(t *testing.T) {
	t.Parallel()
	f := startAdvancing(t, storeWithMapStep(t, "spec"))
	waitForHolder(t, filepath.Join(f.H.SessionsDir, f.ID))
	writeAssistantMessage(t, f.Path, runEndText)
	endTurn(t, f)
	waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.AutoAdvanceAt != nil })

	f.H.Restart(t)
	time.Sleep(2 * countdownDelay) // negative wait: a revived countdown would end within this window
	if s := sessionSnapshot(t, f); s.AutoAdvanceAt != nil || s.Actionable.Reason == "" || len(s.Actionable.Action) == 0 {
		t.Errorf("session after restart = %+v, want no countdown and Continue raised", s)
	}
	if sentHas(t, f, "/clear") {
		t.Error("a restart during the countdown still sent /clear")
	}
}
