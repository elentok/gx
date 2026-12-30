package disk_test

import (
	"testing"
	"time"

	"github.com/elentok/gx/check/checklock"
	"github.com/elentok/gx/gocachegate"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
)

func holdCheckLock(t *testing.T, stateDir string) *checklock.FullLock {
	t.Helper()
	l, err := checklock.AcquireFullLock(stateDir, "", checklock.LockShared, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Release)
	return l
}

// Seams 1, 3 and 4: the go clean waits for the Check lock without the gate and
// without holding dispatch; after the lock it holds both.
func TestDiskCleanLock_GoCleanWaitsForTheCheckLockThenHoldsTheGate(t *testing.T) {
	t.Parallel()
	r := startCleanRig(t, map[string]string{"proj": ""}, 0, 10*gb)
	r.clean.blockUntilCleanup(t)
	lock := holdCheckLock(t, r.h.StateDir)
	r.setFree(3 * gb)
	r.letWatcherRead(t)
	r.wantCalls(t, 0)
	r.disksWhen(t, "not held while waiting", func(d []wire.DiskStatus) bool { return len(d) == 1 && !d[0].Held && d[0].Cleaning })

	// The cleaner has not taken the gate: a second build registers at once.
	gocachegate.Register(r.h.StateDir)()

	lock.Release()
	r.waitCalls(t, 1)
	r.disksWhen(t, "held during the clean", func(d []wire.DiskStatus) bool { return len(d) == 1 && d[0].Held && d[0].Cleaning })

	registered := make(chan func())
	go func() { registered <- gocachegate.Register(r.h.StateDir) }()
	select {
	case <-registered:
		t.Fatal("a build registered while the cleaner held the gate")
	case <-time.After(300 * time.Millisecond):
	}
	r.clean.release()
	(<-registered)()
}

// Seam 2.
func TestDiskCleanLock_OtherCommandRunsWhileTheLockIsHeld(t *testing.T) {
	t.Parallel()
	r := startCleanRig(t, map[string]string{"custom": overrideCmd}, 0, 10*gb)
	holdCheckLock(t, r.h.StateDir)
	r.setFree(3 * gb)
	r.waitCalls(t, 1)
}

// Seam 5.
func TestDiskCleanLock_OneNoticeWhenTheWaitIsLong(t *testing.T) {
	t.Parallel()
	r := startCleanRig(t, map[string]string{"proj": ""}, 0, 10*gb, func(c *server.Config) {
		c.CheckLockNoticeAfter = 100 * time.Millisecond
	})
	lock := holdCheckLock(t, r.h.StateDir)
	r.setFree(3 * gb)
	r.letWatcherRead(t)
	const sub = "waits for the Check lock"
	servertest.Await(t, func() bool { return r.countBodies(sub) == 1 })
	<-time.After(300 * time.Millisecond)
	if n := r.countBodies(sub); n != 1 {
		t.Errorf("wait notices = %d, want 1", n)
	}
	lock.Release()
	r.waitCalls(t, 1)
}

func TestDiskCleanLock_NoNoticeWhenTheWaitIsShort(t *testing.T) {
	t.Parallel()
	r := startCleanRig(t, map[string]string{"proj": ""}, 0, 10*gb)
	lock := holdCheckLock(t, r.h.StateDir)
	r.setFree(3 * gb)
	r.letWatcherRead(t)
	lock.Release()
	r.waitCalls(t, 1)
	if n := r.countBodies("waits for the Check lock"); n != 0 {
		t.Errorf("wait notices = %d, want 0", n)
	}
}

// Seam 6: a test run that starts during the clean queues behind it.
func TestDiskCleanLock_TestRunQueuesBehindTheClean(t *testing.T) {
	t.Parallel()
	r := startCleanRig(t, map[string]string{"proj": ""}, 0, 10*gb)
	r.clean.blockUntilCleanup(t)
	r.setFree(3 * gb)
	r.waitCalls(t, 1)
	got := make(chan struct{})
	go func() {
		l, err := checklock.AcquireFullLock(r.h.StateDir, "", checklock.LockShared, nil)
		if err == nil {
			l.Release()
		}
		close(got)
	}()
	select {
	case <-got:
		t.Fatal("a test run took the Check lock during the clean")
	case <-time.After(300 * time.Millisecond):
	}
	r.clean.release()
	select {
	case <-got:
	case <-time.After(10 * time.Second):
		t.Fatal("the test run did not start after the clean")
	}
}
