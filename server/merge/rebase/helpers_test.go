package rebase_test

import (
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/testutil"
)

var (
	gitOut         = servertest.GitOut
	runGitIn       = servertest.RunGitIn
	leaveIteration = servertest.LeaveIteration
	waitUntil      = servertest.WaitUntil
	chatRecorder   = rigs.ChatRecorder
	waitForChat    = rigs.WaitForChat
)

// startCrashedMerge is a stopped server holding an orphan merge lock on epic-a.
func startCrashedMerge(t *testing.T, opts ...func(*server.Config)) (h *servertest.Harness, store, repo, lockDir string) {
	t.Helper()
	store, repo = t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	h = servertest.StartWithStore(t, store, opts...)
	// Down, so the lock is only seen by the server that restarts onto it.
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	lockDir = rigs.OrphanMergeLock(t, h, "epic-a")
	return h, store, repo, lockDir
}
