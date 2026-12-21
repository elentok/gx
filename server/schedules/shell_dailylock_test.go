package schedules_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	schedrec "github.com/elentok/gx/schedules"
	"github.com/elentok/gx/server/schedules"
)

// startDailyRun starts a blocking Daily run at 09:00 and returns its request;
// the lock stamp sits beside the output.
func startDailyRun(t *testing.T) (*shellRig, schedules.ShellRequest) {
	t.Helper()
	r := newShellRig(t, schedrec.ActionDailyFullCheck)
	started := r.blockUntilKilled()
	r.checkAt(at(9, 0))
	return r, <-started
}

func writeStamp(t *testing.T, req schedules.ShellRequest, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(req.OutputPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(req.OutputPath+".lock", []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestShell_DailyWaitingForTheLockIsNotKilledPastTheLimit(t *testing.T) {
	t.Parallel()
	r, req := startDailyRun(t)
	writeStamp(t, req, "waiting\n")
	r.checkAt(at(9, 0).Add(10 * time.Hour))
	if req.Ctx.Err() != nil {
		t.Fatal("killed while waiting for the Check lock")
	}
	// Let the run end, so its goroutine is done before the temp dirs go.
	writeStamp(t, req, "held 0\n")
	r.checkAt(at(9, 0).Add(20 * time.Hour))
	r.waitStatus(t, schedules.RunFailed)
}

func TestShell_DailyHeldStampMovesTheStartOnce(t *testing.T) {
	t.Parallel()
	r, req := startDailyRun(t)
	writeStamp(t, req, "waiting\n")
	r.checkAt(at(9, 0).Add(7 * time.Hour))
	writeStamp(t, req, "held 25200000\n") // the 7 hours it waited
	r.checkAt(at(9, 0).Add(7*time.Hour + 6*time.Hour - time.Second))
	if req.Ctx.Err() != nil {
		t.Fatal("killed before the limit counted from the end of the wait")
	}
	r.checkAt(at(9, 0).Add(7*time.Hour + 6*time.Hour + time.Second))
	if req.Ctx.Err() == nil {
		t.Fatal("not killed past the limit after the wait; the shift applied more than once?")
	}
	r.waitStatus(t, schedules.RunFailed)
}

func TestShell_DailyWithoutAStampIsKilledAtTheLimit(t *testing.T) {
	t.Parallel()
	r, req := startDailyRun(t)
	r.checkAt(at(9, 0).Add(6*time.Hour - time.Second))
	if req.Ctx.Err() != nil {
		t.Fatal("killed one tick under the limit")
	}
	r.checkAt(at(9, 0).Add(6 * time.Hour))
	if req.Ctx.Err() == nil {
		t.Fatal("not killed at the limit")
	}
	if rec := r.waitStatus(t, schedules.RunFailed); rec.Reason != schedules.ReasonRunLimit {
		t.Errorf("reason = %q, want the run limit", rec.Reason)
	}
}
