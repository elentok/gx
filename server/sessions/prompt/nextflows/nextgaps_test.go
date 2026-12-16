package nextflows_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
)

func (f fx) rateLimit(t *testing.T) {
	t.Helper()
	servertest.Report(t, f.Conv, agentfake.Control{State: "ratelimited"})
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionRateLimited })
}

func (f fx) wantWaiting(t *testing.T, text string) {
	t.Helper()
	if next := f.storedNext(t); next == nil || next["text"] != text || next["held"] == true {
		t.Errorf("stored Next prompt = %v, want %q waiting", next, text)
	}
}

func TestNextGaps_ARestartKeepsTheWaitingNextPromptAndIdleSendsItOnce(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.goWorking(t)
	f.sendNext(t, "later")
	f.H.Restart(t)
	servertest.WaitForHolder(t, f.H.SessionsDir+"/"+f.ID)
	f.wantWaiting(t, "later")
	if got := servertest.Submitted(t, f.Conv); strings.Contains(got, "later") {
		t.Fatalf("submitted = %q after the restart, want nothing typed", got)
	}
	servertest.Report(t, f.Conv, agentfake.Control{State: "idle"})
	servertest.WaitForSubmitted(t, f.Conv, `"later"`+"\n")
	if got := f.waitSent(t, 1); len(got) != 1 {
		t.Errorf("sent entries = %d, want 1", len(got))
	}
}

func TestNextGaps_ARateLimitedSessionKeepsTheNextPromptUntilIdle(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.goWorking(t)
	f.sendNext(t, "later")
	f.rateLimit(t)
	f.wantWaiting(t, "later")
	if got := servertest.Submitted(t, f.Conv); strings.Contains(got, "later") {
		t.Errorf("submitted = %q while Rate-limited, want nothing typed", got)
	}
	if got := f.sent(t); len(got) != 0 {
		t.Errorf("sent entries = %d while Rate-limited", len(got))
	}
	f.idle(t)
	servertest.WaitForSubmitted(t, f.Conv, `"later"`+"\n")
	if got := f.waitSent(t, 1); len(got) != 1 {
		t.Errorf("sent entries = %d, want 1", len(got))
	}
}

func TestNextGaps_SendNextIsRefusedWhenRateLimitedOrStarting(t *testing.T) {
	t.Parallel()
	t.Run("rate-limited", func(t *testing.T) {
		t.Parallel()
		f := start(t)
		f.rateLimit(t)
		res := f.webPost(t, "/v1/sessions/prompt", wire.SessionPromptRequest{ID: f.ID, Text: "x", SendNext: true})
		if !res.Refused || res.Reason != wire.ReasonSessionNotIdle {
			t.Errorf("rate-limited = %+v, want %s", res, wire.ReasonSessionNotIdle)
		}
		if next := f.storedNext(t); next != nil {
			t.Errorf("stored %v", next)
		}
	})
	t.Run("starting", func(t *testing.T) {
		t.Parallel()
		f := start(t)
		// rigs.SeedSession writes a harness with no chat reader, which would refuse first.
		dir := filepath.Join(f.H.SessionsDir, "seeded-starting")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "meta.json")
		meta, err := json.Marshal(map[string]any{"id": "seeded-starting", "harness": string(agentfake.HarnessKind), "project": "proj", "dir": t.TempDir(), "status": map[string]any{"state": wire.SessionStarting}})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, meta, 0o644); err != nil {
			t.Fatal(err)
		}
		res := f.webPost(t, "/v1/sessions/prompt", wire.SessionPromptRequest{ID: "seeded-starting", Text: "x", SendNext: true})
		if !res.Refused || res.Reason != wire.ReasonSessionNotIdle {
			t.Errorf("starting = %+v, want %s", res, wire.ReasonSessionNotIdle)
		}
		if next, _ := servertest.ReadMeta(t, f.H, "seeded-starting")["next_prompt"]; next != nil {
			t.Errorf("stored %v", next)
		}
	})
}

func TestNextGaps_ACrashExitKeepsTheNextPromptAndANewSessionHasNone(t *testing.T) {
	t.Parallel()
	f := start(t)
	if f.storedNext(t) != nil {
		t.Error("a new session has a stored Next prompt")
	}
	f.goWorking(t)
	f.sendNext(t, "later")
	if err := agentfake.SendProgramControl(f.Conv, agentfake.Control{Action: agentfake.ActionExit, Code: 1}); err != nil {
		t.Fatal(err)
	}
	s := servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
	if s.Exit != wire.SessionExitCrashed {
		t.Errorf("exit = %q, want %q", s.Exit, wire.SessionExitCrashed)
	}
	if s.Next == nil || s.Next.Text != "later" {
		t.Errorf("snapshot Next = %+v, want the prompt kept", s.Next)
	}
	if f.nextIsHeld(t) {
		t.Error("Exit held the Next prompt")
	}
}

func TestNextGaps_AFailedNextPromptDeliveryShowsTheSendFailedCardAndKeepsTheHistory(t *testing.T) {
	t.Parallel()
	f := fx{rigs.StartPromptSessionWith(t, 300*time.Millisecond, servertest.WithEnv(agentfake.ProgramClearNeverEnv+"=1"))}
	f.goWorking(t)
	f.sendNext(t, "later")
	f.idle(t)
	card := servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Actionable.Reason != "" }).Actionable
	if card.Kind != wire.DeliverySendFailed || len(card.Action) != 1 || card.Action[0] != "later" {
		t.Errorf("card = %+v, want the Send failed card with the text to resend", card)
	}
	if got := f.sent(t); len(got) != 1 || got[0].Text != "later" {
		t.Errorf("history = %+v, want the one entry kept", got)
	}
}
