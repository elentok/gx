package check

import (
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/check/checklock"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/testutil"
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
	holder, err := checklock.AcquireFullLock(stateDir, "", checklock.LockShared, nil)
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

func TestCheck_ThirdTestRunWaitsForASlot(t *testing.T) {
	repo, _ := registeredCheckRepo(t, `{"test":"true"}`)
	stateDir, err := config.DirsFrom(cmdtest.EnvFor(t)).StateDir()
	if err != nil {
		t.Fatal(err)
	}
	var holders [2]*checklock.FullLock
	for i := range holders {
		if holders[i], err = checklock.AcquireFullLock(stateDir, "", checklock.LockShared, nil); err != nil {
			t.Fatal(err)
		}
		defer holders[i].Release()
	}

	var out string
	done := make(chan int, 1)
	go func() {
		text, code := runCheckCmd(t, repo, "--kind", "test")
		out = text
		done <- code
	}()
	deadline := time.Now().Add(10 * time.Second)
	for len(checklock.ReadWaiting(stateDir)) == 0 {
		select {
		case <-done:
			t.Fatal("a third test run did not wait")
		case <-time.After(10 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatal("run never registered as waiting")
		}
	}
	holders[0].Release()
	waitDone(t, done, "third run")
	if !strings.Contains(out, "check: waiting for the check lock held by") {
		t.Errorf("output %q missing the wait line", out)
	}
}

func TestCheck_AffectedCommandRunHoldsTheLockShared(t *testing.T) {
	repo, _ := registeredCheckRepo(t, `{"test":{"full":"true","affected":"true"}}`)
	stateDir, err := config.DirsFrom(cmdtest.EnvFor(t)).StateDir()
	if err != nil {
		t.Fatal(err)
	}
	holder, err := checklock.AcquireFullLock(stateDir, "", checklock.LockShared, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Release()
	waitDone(t, startCheck(t, repo, "--affected", "--since", "HEAD", "--kind", "test"), "affected run")
}

// A check inside a test run that already holds the lock must not wait for it.
func TestCheck_MarkedRunTakesNoHold(t *testing.T) {
	repo, _ := registeredCheckRepo(t, `{"test":"true"}`)
	stateDir, err := config.DirsFrom(cmdtest.EnvFor(t)).StateDir()
	if err != nil {
		t.Fatal(err)
	}
	holder, err := checklock.AcquireFullLock(stateDir, "", checklock.LockExclusive, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Release()

	for _, mark := range []string{brief.EnvCheckRun, brief.EnvHeavyRun} {
		cmdtest.SetEnvFor(t, mark, "1")
		waitDone(t, startCheck(t, repo, "--kind", "test"), "run marked "+mark)
		cmdtest.SetEnvFor(t, mark, "")
	}

	unmarked := startCheck(t, repo, "--kind", "test")
	testutil.WaitFor(t, 10*time.Second, "the unmarked run to wait", func() bool {
		return len(checklock.ReadWaiting(stateDir)) == 1
	})
	holder.Release()
	waitDone(t, unmarked, "unmarked run")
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
			holder, err := checklock.AcquireFullLock(stateDir, "", checklock.LockShared, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer holder.Release()

			exclusive := startCheck(t, repo, args...)
			deadline := time.Now().Add(10 * time.Second)
			for len(checklock.ReadWaiting(stateDir)) == 0 {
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
