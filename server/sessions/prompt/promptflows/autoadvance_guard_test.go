package promptflows_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
)

// autoSendOnce ends a turn on the run-end line and waits for the countdown to
// send Continue.
func autoSendOnce(t *testing.T, f *grillingFixture) {
	t.Helper()
	endTurn(t, f)
	waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.AutoAdvanceAt != nil })
	waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.AutoAdvanceAt == nil && s.Actionable.Reason == "" })
	writeClearedRunEnd(t, f)
}

// writeClearedRunEnd writes the next run-end line after a /clear: the box fake
// moves the session to a new conversation with its own transcript.
func writeClearedRunEnd(t *testing.T, f *grillingFixture) {
	t.Helper()
	cleared := filepath.Join(filepath.Dir(f.Path), f.Conv+agentfake.ProgramClearedSuffix+".jsonl")
	writeAssistantMessage(t, cleared, runEndText)
}

// Large: the five-send cap could fail and a design keep continuing itself with no person; needs repeated run ends from a fake agent and real countdowns.
func TestAutoAdvance_StopsAfterFiveSendsWithNoInput(t *testing.T) {
	t.Parallel()
	f := startAdvancing(t, storeWithMapStep(t, "spec"))
	waitForHolder(t, filepath.Join(f.H.SessionsDir, f.ID))
	writeAssistantMessage(t, f.Path, runEndText)
	for range 5 {
		autoSendOnce(t, f)
	}
	endTurn(t, f)
	waitUntil(t, "the guard's banner", func() bool { return len(f.H.Banners.Sent()) > 0 })
	time.Sleep(2 * countdownDelay) // negative wait: a countdown would start and end within this window

	got := sessionSnapshot(t, f)
	if got.AutoAdvanceAt != nil || got.Actionable.Reason == "" || len(got.Actionable.Action) == 0 {
		t.Errorf("session = %+v, want no countdown and Continue raised", got)
	}
	if n := autoSends(t, f); n != 5 {
		t.Errorf("auto sends = %d, want 5", n)
	}
	if b, s := f.H.Banners.Sent(), f.H.Sounds.Played(); len(b) != 1 || len(s) != 1 {
		t.Errorf("banners = %v, sounds = %v, want one of each", b, s)
	}
}

func TestAutoAdvance_InputAndSwitchFlipResetTheCount(t *testing.T) {
	t.Parallel()
	for name, input := range map[string]func(t *testing.T, f *grillingFixture){
		"pane input":  func(t *testing.T, f *grillingFixture) { clearByInput(t, f.H, f.ID) },
		"switch flip": func(t *testing.T, f *grillingFixture) { setSwitch(t, f, false) },
	} {
		t.Run(name, func(t *testing.T) {
			// Held: a countdown that ends mid-test sends again, and gx's typing
			// blocks the input.
			f := startHeldAdvancing(t, storeWithMapStep(t, "spec"))
			waitForHolder(t, filepath.Join(f.H.SessionsDir, f.ID))
			writeAssistantMessage(t, f.Path, runEndText)
			endTurn(t, f)
			waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.AutoAdvanceAt != nil })
			if !f.H.Server.Prompt().ReleaseAutoAdvance(f.ID) {
				t.Fatal("no countdown to release")
			}
			// The countdown clears before gx types, and gx blocks the input while
			// it does.
			waitForSent(t, f, "/clear", "/gx-design proj:map")
			writeClearedRunEnd(t, f)
			endTurn(t, f)
			waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.AutoAdvanceAt != nil })
			if n := autoSends(t, f); n != 1 {
				t.Fatalf("auto sends = %d before the input, want 1", n)
			}
			input(t, f)
			waitUntil(t, "the count reset", func() bool { return autoSends(t, f) == 0 })
		})
	}
}

// A Continue that starts a run on a research ticket is not counted against the
// cap: that run never waits for the person. One on a grilling ticket is.
func TestAutoAdvance_ResearchTicketRunsAreNotCounted(t *testing.T) {
	t.Parallel()
	for typ, want := range map[string]int{"research": 0, "grilling": 1} {
		t.Run(typ, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			md := "---\nkind: map\ndesign_step: resolve-tickets\n---\n\n## Destination\n\nA place.\n"
			if err := os.MkdirAll(filepath.Join(store, "proj", "map"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(store, "proj", "map", "ticket.md"), []byte(md), 0o644); err != nil {
				t.Fatal(err)
			}
			f := startHeldAdvancing(t, store)
			servertest.WriteTicketWith(t, store, "proj", "map", "01", "first", servertest.TicketOpts{Type: typ})
			waitForHolder(t, filepath.Join(f.H.SessionsDir, f.ID))
			writeAssistantMessage(t, f.Path, runEndText)
			endTurn(t, f)
			waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.AutoAdvanceAt != nil })
			if !f.H.Server.Prompt().ReleaseAutoAdvance(f.ID) {
				t.Fatal("no countdown to release")
			}
			// gx takes the send back off the count before it types the ticket's address.
			waitForSent(t, f, "/clear", "/gx-design proj:map/01")
			if n := autoSends(t, f); n != want {
				t.Errorf("auto sends = %d, want %d", n, want)
			}
		})
	}
}

func setSwitch(t *testing.T, f *grillingFixture, on bool) {
	t.Helper()
	if res, err := f.H.Client.Sessions.SetAutoAdvance(f.Ctx, f.ID, on); err != nil || res.Refused {
		t.Fatalf("switch = %+v, %v", res, err)
	}
}

// Large: switching on over a raised Continue could start no countdown and send nothing; needs the live server, a real timer and a fake agent to type into.
func TestAutoAdvance_SwitchingOnOverARaisedContinueStartsTheCountdown(t *testing.T) {
	t.Parallel()
	f := startAdvancing(t, storeWithMapStep(t, "spec"))
	waitForHolder(t, filepath.Join(f.H.SessionsDir, f.ID))
	setSwitch(t, f, false)
	writeAssistantMessage(t, f.Path, runEndText)
	endTurn(t, f)
	waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Actionable.Reason != "" })
	time.Sleep(2 * countdownDelay) // negative wait: a countdown would start and end within this window
	if sentHas(t, f, "/clear") || sessionSnapshot(t, f).AutoAdvanceAt != nil {
		t.Fatal("a countdown ran with the switch off")
	}

	setSwitch(t, f, true)
	waitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.AutoAdvanceAt != nil })
	waitForSent(t, f, "/clear", "/gx-design proj:map")
}
