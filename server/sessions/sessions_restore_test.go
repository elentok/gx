package sessions_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/testutil/agentfake"
)

func resumeOnStart(c *server.Config) { c.AgentsResumeOnStart = true }

var waitForSnapshot = rigs.WaitForSnapshot

func TestRestart_ReattachesLiveHolderAndRaisesMissedDone(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := startFakeSession(t)
	report(t, conv, agentfake.Control{State: "working"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	report(t, conv, agentfake.Control{State: "done"})

	h.Restart(t)
	got := waitForSnapshot(ctx, t, h, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
	if !got.Unread.Unread || got.Unread.Resumed || got.Name != "proj-1" {
		t.Errorf("reattached session = %+v, want proj-1 unread, not resumed", got)
	}
	if run := readMeta(t, h, id)["run"]; run != nil {
		t.Errorf("run = %v, want the same run", run)
	}
	report(t, conv, agentfake.Control{State: "working"})
	waitForSnapshot(ctx, t, h, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
}

func TestRestart_AutoResumesDeadWorkingHolderOnce(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := startFakeSessionWith(t, wire.CreateSessionRequest{}, resumeOnStart)
	report(t, conv, agentfake.Control{State: "working"})
	waitForSession(ctx, t, h, evs, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionWorking })
	killWhileDown(t, h, id)

	h.Restart(t)
	got := waitForSnapshot(ctx, t, h, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionStarting })
	if !got.Unread.Unread || !got.Unread.Resumed {
		t.Errorf("resumed session unread = %+v, want unread resumed", got.Unread)
	}
	if run := readMeta(t, h, id)["run"]; run != 1.0 {
		t.Errorf("run = %v, want 1", run)
	}
	waitForHolder(t, filepath.Join(h.SessionsDir, id))
	report(t, conv, agentfake.Control{State: "idle"})
	got = waitForSnapshot(ctx, t, h, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle })
	if !got.Unread.Resumed {
		t.Errorf("idle session unread = %+v, want the resumed marker kept", got.Unread)
	}
}

func TestRestart_ResumedChildExitingAtOnceStaysCrashed(t *testing.T) {
	t.Parallel()
	h, ctx, _, id, conv := startFakeSessionWith(t, wire.CreateSessionRequest{}, resumeOnStart)
	killWhileDown(t, h, id)

	h.Restart(t)
	waitForHolder(t, filepath.Join(h.SessionsDir, id))
	if err := agentfake.SendProgramControl(conv, agentfake.Control{Action: agentfake.ActionExit, Code: 0}); err != nil {
		t.Fatal(err)
	}
	got := waitForSnapshot(ctx, t, h, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
	if got.Exit != wire.SessionExitCrashed || !got.Unread.Unread {
		t.Errorf("session = %+v, want exited crashed and unread", got)
	}
	if run := readMeta(t, h, id)["run"]; run != 1.0 {
		t.Errorf("run = %v, want 1: no second try", run)
	}
}

func TestRestart_DeadHolderWithoutAutoResumeIsCrashed(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		harness string
		opts    []func(*server.Config)
		unread  bool
	}{
		"restore-on-start off":  {harness: string(agentfake.HarnessKind)},
		"harness cannot resume": {harness: string(agentfake.NoResumeHarnessKind), opts: []func(*server.Config){resumeOnStart}, unread: true},
	} {
		t.Run(name, func(t *testing.T) {
			h, ctx, _, id, _ := startFakeSessionWith(t, wire.CreateSessionRequest{Harness: tc.harness}, tc.opts...)
			killWhileDown(t, h, id)

			h.Restart(t)
			got := waitForSnapshot(ctx, t, h, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
			if got.Exit != wire.SessionExitCrashed || got.Unread.Unread != tc.unread || got.Unread.Resumed {
				t.Errorf("session = %+v, want exited crashed, unread %v", got, tc.unread)
			}
			if run := readMeta(t, h, id)["run"]; run != nil {
				t.Errorf("run = %v, want no resume", run)
			}
		})
	}
}

func TestRestart_StoppedAndExitedSessionsStay(t *testing.T) {
	t.Parallel()
	h, ctx, evs, stopped, _ := startFakeSessionWith(t, wire.CreateSessionRequest{}, resumeOnStart)
	stopFakeSession(ctx, t, h, evs, stopped)
	exited := createFakeSession(ctx, t, h)
	exitedConv, _ := readMeta(t, h, exited)["conversation_id"].(string)
	waitForHolder(t, filepath.Join(h.SessionsDir, exited))
	if err := agentfake.SendProgramControl(exitedConv, agentfake.Control{Action: agentfake.ActionExit, Code: 0}); err != nil {
		t.Fatal(err)
	}
	waitForSession(ctx, t, h, evs, exited, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
	dead := createFakeSession(ctx, t, h)
	killWhileDown(t, h, dead)

	h.Restart(t)
	// Auto-resumes start after the scan, so by the dead one's the others are settled.
	waitForSnapshot(ctx, t, h, dead, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionStarting })
	for _, id := range []string{stopped, exited} {
		got := waitForSnapshot(ctx, t, h, id, func(wire.SessionInfo) bool { return true })
		if got.Status.State != wire.SessionExited || got.Exit != wire.SessionExitClean {
			t.Errorf("session %s = %+v, want still exited clean", id, got)
		}
		if run := readMeta(t, h, id)["run"]; run != nil {
			t.Errorf("session %s run = %v, want no resume", id, run)
		}
	}
}

func TestRestart_RestoreAgainMakesNoSecondSession(t *testing.T) {
	t.Parallel()
	h, ctx, evs, id, conv := idleChat(t, wire.CreateSessionRequest{})
	registerProj(t, h)
	stopFakeSession(ctx, t, h, evs, id)
	removeChat(ctx, t, h, id, false)
	restored, _ := restoreRemoved(ctx, t, h, wire.SessionResumeRequest{ID: conv})
	waitForHolder(t, filepath.Join(h.SessionsDir, restored))
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	h.Restart(t)

	again, _ := restoreRemoved(ctx, t, h, wire.SessionResumeRequest{ID: conv})

	if n := sessionCount(ctx, t, h); again != restored || n != 1 {
		t.Errorf("second restore = %s with %d sessions, want %s alone", again, n, restored)
	}
}

func createFakeSession(ctx context.Context, t *testing.T, h *servertest.Harness) string {
	t.Helper()
	res, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: "proj", Dir: t.TempDir(), Harness: string(agentfake.HarnessKind)})
	if err != nil || res.Session == nil {
		t.Fatalf("create = %+v, %v", res, err)
	}
	return res.Session.ID
}
