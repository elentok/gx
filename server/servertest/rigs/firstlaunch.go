package rigs

import (
	"context"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
)

// WaitFirstLaunch waits for QueueRowTicket's first prompt on fake. A launch is
// a scheduler poll plus git worktree setup on a temp repo, and both slow down
// with every parallel test and CPU burner, so no fixed budget fits: it waits
// until shortly before the test binary's own -timeout. A ticket that gets a
// pause reason before any prompt will never launch, so that fails at once.
func WaitFirstLaunch(t *testing.T, h *servertest.Harness, fake NamedFake) {
	t.Helper()
	budget := 5 * time.Minute
	if d, ok := t.Deadline(); ok {
		budget = max(time.Second, time.Until(d)-5*time.Second)
	}
	servertest.WaitState(t, budget, "the ticket to launch", func() (bool, string) {
		if len(fake.Prompts(ResumeLabel)) > 0 {
			return true, ""
		}
		tail := h.LogTail(20)
		if d, err := h.Client.Reads.Detail(context.Background(), QueueRowTicket); err == nil && d.PauseReason != "" {
			t.Fatalf("%s paused before it launched: %q\nserver log tail:\n%s", QueueRowTicket, d.PauseReason, tail)
		}
		return false, tail
	})
}
