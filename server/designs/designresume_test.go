package designs_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/sessions/prompt"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/agentfake"
)

func resumeEndedDesigns(c *server.Config) { c.ResumeEndedDesigns = true }

// startResuming starts a server that resumes ended Designs, with one live
// design session on the map at step.
func startResuming(t *testing.T, step string, opts ...func(*server.Config)) (designsFixture, string) {
	t.Helper()
	f := startDesignsAt(t, step, append(opts, resumeEndedDesigns)...)
	res := f.open(t, "proj:map", false)
	if res.Refused || res.Session == nil {
		t.Fatalf("open = %+v", res)
	}
	return f, res.Session.ID
}

// conversation is the id the session's agent listens on, once its holder serves.
func (f designsFixture) conversation(t *testing.T, id string) string {
	t.Helper()
	waitForHolder(t, filepath.Join(f.h.SessionsDir, id))
	conv, _ := readMeta(t, f.h, id)["conversation_id"].(string)
	return conv
}

func (f designsFixture) crash(t *testing.T, id string) {
	t.Helper()
	c := agentfake.Control{Action: agentfake.ActionExit, Code: 1}
	if err := agentfake.SendProgramControl(f.conversation(t, id), c); err != nil {
		t.Fatal(err)
	}
}

// onlyLive waits until exactly one session is live and it is not old.
func (f designsFixture) onlyLive(t *testing.T, old string) string {
	t.Helper()
	var id string
	waitFor(t, func() bool {
		live := f.live(t)
		if len(live) != 1 || live[0].ID == old {
			return false
		}
		id = live[0].ID
		return true
	})
	return id
}

// resumed waits for the n-th resume and returns the session it started.
func (f designsFixture) resumed(t *testing.T, old string, n int) string {
	t.Helper()
	f.waitForLog(t, `"design resumed"`, n)
	id := f.onlyLive(t, old)
	if got := readMeta(t, f.h, id)["auto_sends"]; got != float64(n) {
		t.Errorf("auto_sends = %v, want %d", got, n)
	}
	return id
}

// notResumed waits for the refusal to be logged with reason, then checks that
// live sessions remain.
func (f designsFixture) notResumed(t *testing.T, reason string, live int) {
	t.Helper()
	f.waitForLog(t, `"design not resumed"`, 1)
	want := fmt.Sprintf(`"reason":%q`, reason)
	if log := f.serverLog(t); !strings.Contains(log, want) {
		t.Errorf("server log has no %s", want)
	}
	waitFor(t, func() bool { return len(f.live(t)) == live })
}

func TestDesignResume_AnEndedCreateTicketsSessionStartsANewOne(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(designsFixture, *testing.T, string){
		"crash":         designsFixture.crash,
		"person's stop": designsFixture.stop,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f, id := startResuming(t, "create-tickets")
			end(f, t, id)
			f.resumed(t, id, 1)
		})
	}
}

func TestDesignResume_AutoAdvanceOffStartsNothing(t *testing.T) {
	t.Parallel()
	f, id := startResuming(t, "create-tickets")
	if res, err := f.h.Client.Sessions.SetAutoAdvance(f.ctx, id, false); err != nil || res.Refused {
		t.Fatalf("auto-advance off = %+v, %v", res, err)
	}
	f.crash(t, id)
	f.notResumed(t, "auto-advance is off", 0)
}

func TestDesignResume_AnotherStepStartsNothing(t *testing.T) {
	t.Parallel()
	f, id := startResuming(t, "spec")
	f.crash(t, id)
	f.notResumed(t, "the step is not create-tickets", 0)
}

func TestDesignResume_NewSessionStartsOneOnly(t *testing.T) {
	t.Parallel()
	f, old := startResuming(t, "create-tickets")
	res := f.open(t, "proj:map", true)
	if res.Refused || res.Session == nil || res.Session.ID == old {
		t.Fatalf("new session = %+v", res)
	}
	f.notResumed(t, "the Design has a live session", 1)
}

func TestDesignResume_CrashingAgainAndAgainStopsAtTheCap(t *testing.T) {
	t.Parallel()
	f, id := startResuming(t, "create-tickets")
	for n := 1; n <= prompt.MaxAutoSends; n++ {
		f.crash(t, id)
		id = f.resumed(t, id, n)
		// The new session's own first prompt must not reset the count.
		servertest.Report(t, f.conversation(t, id), agentfake.Control{State: "idle"})
		waitFor(t, func() bool { return readMeta(t, f.h, id)["first_prompt"] == nil })
		if got := readMeta(t, f.h, id)["auto_sends"]; got != float64(n) {
			t.Fatalf("auto_sends after the first prompt = %v, want %d", got, n)
		}
	}
	f.crash(t, id)
	f.notResumed(t, "too many in a row", 0)
}

func TestDesignResume_ADeadHolderFoundAtStartCounts(t *testing.T) {
	t.Parallel()
	f, id := startResuming(t, "create-tickets")
	servertest.KillWhileDown(t, f.h, id)
	f.h.Restart(t)
	f.resumed(t, id, 1)
}

func TestDesignResume_AnArchiveStopStartsNothing(t *testing.T) {
	t.Parallel()
	f, _ := startResuming(t, "create-tickets")
	// Before step done, only a stamped completed_at lets a Design archive.
	md := "---\nkind: map\ndesign_step: create-tickets\ncompleted_at: 2026-01-02T03:04:05Z\n---\n"
	// Atomic: a store rescan between a truncate and a write would index the
	// epic as not a map, and Archive would refuse with cleanup-not-done.
	if err := fsutil.WriteFileAtomic(filepath.Join(f.h.TicketStore, "proj", "map", "ticket.md"), []byte(md)); err != nil {
		t.Fatal(err)
	}
	// The fixture's -impl ticket is open, which would refuse the Archive.
	if err := os.RemoveAll(filepath.Join(f.h.TicketStore, "proj", "map-impl")); err != nil {
		t.Fatal(err)
	}
	res, err := f.h.Client.Admin.ArchiveEpics(f.ctx, []string{"proj:map"}, true, false)
	if err != nil || len(res.Results) != 1 || res.Results[0].Status != wire.TargetDone {
		t.Fatalf("archive = %+v, %v", res, err)
	}
	f.notResumed(t, "gx stopped the session", 0)
}

func TestDesignResume_AHoldStopStartsNothing(t *testing.T) {
	t.Parallel()
	f, id := startResuming(t, "create-tickets")
	res, err := f.h.Client.Admin.HoldEpics(f.ctx, []string{"proj:map"}, true, false)
	if err != nil || res.Results[0].Refused() {
		t.Fatalf("hold = %+v, %v", res, err)
	}
	waitFor(t, func() bool { return f.sessionExited(t, id) })
	f.notResumed(t, "gx stopped the session", 0)
}
