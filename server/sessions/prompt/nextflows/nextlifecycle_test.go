package nextflows_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil/agentfake"
)

func (f fx) idle(t *testing.T) {
	t.Helper()
	servertest.Report(t, f.Conv, agentfake.Control{State: "idle"})
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.Promptable() })
}

func (f fx) nextIsHeld(t *testing.T) bool {
	t.Helper()
	next := f.StoredNext(t)
	if next == nil {
		t.Fatal("no Next prompt stored")
	}
	held, _ := next["held"].(bool)
	return held
}

func TestNextLifecycle_InterruptHoldsTheNextPromptSoIdleSendsNothing(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.GoWorking(t)
	f.SendNext(t, "later")
	if res, err := f.H.Client.Sessions.Interrupt(f.Ctx, f.ID); err != nil || res.Refused {
		t.Fatalf("interrupt = %+v, %v", res, err)
	}
	if !f.nextIsHeld(t) {
		t.Error("Next prompt not held after Interrupt")
	}
	f.idle(t)
	if got := servertest.Submitted(t, f.Conv); got == "" || got == `"later"`+"\n" {
		t.Errorf("submitted = %q, want only the interrupt key", got)
	}
	if !f.nextIsHeld(t) {
		t.Error("Next prompt not kept held at Idle")
	}
	if got := f.sent(t); len(got) != 0 {
		t.Errorf("sent entries = %d", len(got))
	}
}

func TestNextLifecycle_RefusedInterruptLeavesTheNextPromptWaiting(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.GoWorking(t)
	f.SendNext(t, "later")
	res := f.WebPost(t, "/v1/sessions/interrupt", wire.SessionRequest{ID: f.ID, State: "stale"})
	if !res.Refused || res.Reason != wire.ReasonStale {
		t.Fatalf("interrupt with a stale token = %+v", res)
	}
	if f.nextIsHeld(t) {
		t.Error("a refused Interrupt held the Next prompt")
	}
}

func TestNextLifecycle_AFailedInterruptPublishesTheHeldNextPrompt(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.GoWorking(t)
	// Hiding the socket fails the dial while the session stays Working; ending
	// the holder would race the watcher that marks the session Exited.
	sock := holder.SocketPath(filepath.Join(f.H.SessionsDir, f.ID))
	if err := os.Rename(sock, sock+".hidden"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Rename(sock+".hidden", sock) })
	interrupt := func() (published bool) {
		t.Helper()
		events := rigs.EventStream(t, f.H)
		if res, err := f.H.Client.Sessions.Interrupt(f.Ctx, f.ID); err == nil {
			t.Fatalf("interrupt with no holder = %+v, want an error", res)
		}
		quiet := time.After(300 * time.Millisecond)
		for {
			select {
			case ev := <-events:
				if ev.Type == wire.EventSessionChanged && ev.Address == f.ID {
					return true
				}
			case <-quiet:
				return false
			}
		}
	}

	if interrupt() {
		t.Error("interrupt with no Next prompt published session-changed")
	}
	f.SendNext(t, "later")
	if !interrupt() {
		t.Error("no session-changed after the interrupt held the Next prompt")
	}
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Next != nil && s.Next.Held })
	if interrupt() {
		t.Error("interrupt with an already held Next prompt published session-changed")
	}
}

func TestNextLifecycle_ATurnEndingByItselfSendsTheNextPromptOnce(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.GoWorking(t)
	f.SendNext(t, "later")
	f.idle(t)
	servertest.WaitForSubmitted(t, f.Conv, `"later"`+"\n")
	if got := f.waitSent(t, 1); len(got) != 1 {
		t.Errorf("sent entries = %d, want 1", len(got))
	}
}

func TestNextLifecycle_ExitKeepsAndRestoreHoldsTheNextPrompt(t *testing.T) {
	t.Parallel()
	f := start(t)
	f.GoWorking(t)
	f.SendNext(t, "later")
	if res, err := f.H.Client.Sessions.Stop(f.Ctx, f.ID); err != nil || res.Refused {
		t.Fatalf("stop = %+v, %v", res, err)
	}
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
	if f.nextIsHeld(t) {
		t.Error("Exit changed the Next prompt")
	}
	if res, err := f.H.Client.Sessions.Resume(f.Ctx, f.ID); err != nil || res.Refused {
		t.Fatalf("restore = %+v, %v", res, err)
	}
	if !f.nextIsHeld(t) {
		t.Error("Restore did not hold the Next prompt")
	}
	f.idle(t)
	if got := f.sent(t); len(got) != 0 {
		t.Errorf("sent entries after Restore = %d", len(got))
	}
	if res := f.nextOp(t, ops.NextOpSendNow); res.Refused {
		t.Fatalf("send now after Restore = %+v", res)
	}
	if got := f.waitSent(t, 1); len(got) != 1 {
		t.Errorf("sent entries = %d, want 1", len(got))
	}
}

func TestNextLifecycle_RemovingTheChatDeletesTheNextPromptAndItsImages(t *testing.T) {
	t.Parallel()
	f := start(t)
	ids, paths := f.Upload(t, 1)
	f.GoWorking(t)
	f.SendNext(t, "later", ids...)
	if res, err := f.H.Client.Sessions.Stop(f.Ctx, f.ID); err != nil || res.Refused {
		t.Fatalf("stop = %+v, %v", res, err)
	}
	servertest.WaitForSession(f.Ctx, t, f.H, f.Evs, f.ID, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
	if res, err := f.H.Client.Sessions.Remove(f.Ctx, f.ID); err != nil || res.Refused {
		t.Fatalf("remove = %+v, %v", res, err)
	}
	for _, p := range append(paths, filepath.Join(f.H.SessionsDir, f.ID, "meta.json")) {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s still there: %v", p, err)
		}
	}
}
