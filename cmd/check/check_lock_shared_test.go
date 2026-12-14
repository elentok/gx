package check

import (
	"testing"
	"time"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/config"
)

// startCheck runs `gx check` in the background and returns its exit code channel.
func startCheck(t *testing.T, repo string, args ...string) <-chan int {
	t.Helper()
	done := make(chan int, 1)
	go func() { _, code := runCheckCmd(t, repo, args...); done <- code }()
	return done
}

func waitDone(t *testing.T, done <-chan int, what string) {
	t.Helper()
	select {
	case code := <-done:
		// 3 is "no applicable checks": a changed-files run of a clean repo.
		if code != 0 && code != 3 {
			t.Errorf("%s: exit %d", what, code)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("%s did not finish", what)
	}
}

func TestCheck_TestRunsHoldTheLockShared(t *testing.T) {
	repo, _ := registeredCheckRepo(t, `{"test":"true"}`)
	stateDir, err := config.DirsFrom(cmdtest.EnvFor(t)).StateDir()
	if err != nil {
		t.Fatal(err)
	}
	holder, err := check.AcquireFullLock(stateDir, "", check.LockShared, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Release()
	for _, args := range [][]string{
		{"--kind", "test"},
		{"--since", "HEAD", "--kind", "test"},
	} {
		waitDone(t, startCheck(t, repo, args...), "shared run "+args[0])
	}
}

func TestCheck_AffectedCommandRunHoldsTheLockShared(t *testing.T) {
	repo, _ := registeredCheckRepo(t, `{"test":{"full":"true","affected":"true"}}`)
	stateDir, err := config.DirsFrom(cmdtest.EnvFor(t)).StateDir()
	if err != nil {
		t.Fatal(err)
	}
	holder, err := check.AcquireFullLock(stateDir, "", check.LockShared, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Release()
	waitDone(t, startCheck(t, repo, "--affected", "--since", "HEAD", "--kind", "test"), "affected run")
}

func TestCheck_FullAndFallbackRunsWaitForSharedHoldersAndBlockNewOnes(t *testing.T) {
	for _, args := range [][]string{
		{"--full", "--kind", "test"},
		{"--affected", "--since", "HEAD", "--kind", "test"},
	} {
		t.Run(args[0], func(t *testing.T) {
			repo, _ := registeredCheckRepo(t, `{"test":"true"}`)
			stateDir, err := config.DirsFrom(cmdtest.EnvFor(t)).StateDir()
			if err != nil {
				t.Fatal(err)
			}
			holder, err := check.AcquireFullLock(stateDir, "", check.LockShared, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer holder.Release()

			exclusive := startCheck(t, repo, args...)
			deadline := time.Now().Add(10 * time.Second)
			for len(check.ReadWaiting(stateDir)) == 0 {
				if time.Now().After(deadline) {
					t.Fatal("run never registered as waiting")
				}
				<-time.After(10 * time.Millisecond)
			}
			// Once it waits, a new shared run queues behind it.
			later := startCheck(t, repo, "--kind", "test")
			select {
			case <-exclusive:
				t.Fatal("run did not wait for the shared holder")
			case <-later:
				t.Fatal("a shared run started while an exclusive one waited")
			case <-time.After(500 * time.Millisecond):
			}
			holder.Release()
			waitDone(t, exclusive, "exclusive run")
			waitDone(t, later, "later shared run")
		})
	}
}
