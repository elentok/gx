package sessions_test

import (
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/testutil/agentfake"
)

// titleQuiet is how long no session-changed event must arrive to count as none:
// far above the time a title takes from the fake to an event.
const titleQuiet = time.Second

func TestCodexBlockedReport_BlocksUntilTheWorkingReport(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"permission", "question"} {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			f := rigs.StartCodexPromptSession(t)
			report(t, f.Conv, agentfake.Control{State: "blocked", Kind: kind})
			want := wire.SessionStatus{State: wire.SessionBlocked, Kind: kind}
			waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status == want })
			report(t, f.Conv, agentfake.Control{State: "working"})
			waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
		})
	}
}

// Large: a blocked session could send title updates, which needs a live session over several ticks.
func TestCodexTitleBlink_BlockedSessionSendsNoUpdate(t *testing.T) {
	t.Parallel()
	f := rigs.StartCodexPromptSession(t)
	f.Block(t, agentfake.Control{Action: agentfake.ActionReport, State: "blocked", Kind: "question"})
	title(t, f.Conv, "Fix bug")
	waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Name == "Fix bug" })
	// Events the block and the first name still owe.
	sessionChangedBeforeQuiet(f.Evs, f.ID)

	for range 3 {
		title(t, f.Conv, "[ ! ] Action Required")
		title(t, f.Conv, "[ . ] Action Required")
	}
	if sessionChangedBeforeQuiet(f.Evs, f.ID) {
		t.Fatal("a blinking title sent a session-changed event")
	}

	title(t, f.Conv, "Fix the other bug")
	servertest.WaitForEvent(f.Ctx, t, f.Evs, wire.EventSessionChanged, f.ID)
	got := waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Name == "Fix the other bug" })
	if got.Status.State != wire.SessionBlocked {
		t.Errorf("state = %s, want still blocked", got.Status.State)
	}
}

// sessionChangedBeforeQuiet reads evs until no session-changed event for id
// arrives for titleQuiet, and reports whether any did. It stops at the first
// few, so a stream that never goes quiet still returns.
func sessionChangedBeforeQuiet(evs <-chan wire.Event, id string) (changed bool) {
	quiet := time.After(titleQuiet)
	for seen := 0; seen < 20; {
		select {
		case ev, open := <-evs:
			if !open {
				return changed
			}
			if ev.Type == wire.EventSessionChanged && ev.Address == id {
				changed, seen = true, seen+1
				quiet = time.After(titleQuiet)
			}
		case <-quiet:
			return changed
		}
	}
	return changed
}
