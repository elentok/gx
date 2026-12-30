package check

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/check/checklock"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/config"
)

// Large: the lock stamp could stay "waiting" or lose the waited time, which needs a real held lock and clock.
func TestCheckLockStamp_EndsAsHeldWithTheWaitedTime(t *testing.T) {
	repo, _ := registeredCheckRepo(t, `{"test":{"full":"true"}}`)
	stateDir, err := config.DirsFrom(cmdtest.EnvFor(t)).StateDir()
	if err != nil {
		t.Fatal(err)
	}
	lock, err := checklock.AcquireFullLock(stateDir, "", checklock.LockExclusive, nil)
	if err != nil {
		t.Fatal(err)
	}
	stamp := filepath.Join(t.TempDir(), "run.lock")
	done := make(chan int, 1)
	go func() {
		_, code := runCheckCmd(t, repo, "--full", "--kind", "test", "--lock-stamp", stamp)
		done <- code
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if waiting, _, _ := check.ReadLockStamp(stamp); waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the stamp never read waiting")
		}
		<-time.After(10 * time.Millisecond)
	}
	<-time.After(300 * time.Millisecond)
	lock.Release()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("run did not finish after release")
	}
	waiting, held, waited := check.ReadLockStamp(stamp)
	if waiting || !held || waited < 250*time.Millisecond {
		t.Errorf("stamp = waiting %v, held %v, waited %v; want held with about the 300ms the holder kept the lock", waiting, held, waited)
	}
}
