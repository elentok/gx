package fixturectl

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/elentok/gx/testutil/gxfixture/stableroot"
)

const (
	// StopLimit is how long a live fixture gets to end before it is killed.
	StopLimit = time.Minute
	stopPoll  = 50 * time.Millisecond
)

// stopper holds what `stop` does to the outside world, for tests to replace.
type stopper struct {
	out    io.Writer
	signal func(pid int) error
	limit  time.Duration
	reaper stableroot.Reaper
}

// stopping is one matched fixture on its way out.
type stopping struct {
	pidRecord
	// lock is the fixture's lock file, opened before the request: the fixture
	// unlinks it while still running. nil when there is none.
	lock *os.File
	dead bool
}

// stop ends every matching fixture and returns once each is gone. All are asked
// first, so that their limits do not add up.
func (s stopper) stop(target, worktree string, roots []string) error {
	found, err := matches("stop", target, worktree, roots)
	if err != nil {
		return err
	}
	var asked []stopping
	var errs []error
	for _, r := range found {
		f, err := s.request(r)
		if err != nil {
			errs = append(errs, fmt.Errorf("stop %s (pid %d): %w", r.Scenario, r.PID, err))
			continue
		}
		asked = append(asked, f)
	}
	deadline := time.Now().Add(s.limit)
	for _, f := range asked {
		if err := s.finish(f, deadline); err != nil {
			errs = append(errs, fmt.Errorf("stop %s (pid %d): %w", f.Scenario, f.PID, err))
		}
		if f.lock != nil {
			_ = f.lock.Close()
		}
	}
	return errors.Join(errs...)
}

// request asks a live fixture to shut down. Older fixtures only understand
// SIGTERM.
func (s stopper) request(r pidRecord) (stopping, error) {
	// Processes name the root with symlinks resolved. The parent is resolved,
	// as the root itself may be gone already.
	parent, err := filepath.EvalSymlinks(filepath.Dir(r.root))
	if err != nil {
		return stopping{}, err
	}
	r.root = filepath.Join(parent, filepath.Base(r.root))
	f := stopping{pidRecord: r}
	f.lock, err = os.Open(filepath.Join(r.root, lockFileName))
	if err != nil && !os.IsNotExist(err) {
		return f, err
	}
	if f.dead = f.lock == nil || lockFree(f.lock); f.dead {
		return f, nil
	}
	if r.StopFile {
		err = requestStop(r.root)
	} else {
		err = s.signal(r.PID)
	}
	if err != nil {
		_ = f.lock.Close()
	}
	return f, err
}

// finish waits for the fixture to end, kills it at deadline, and cleans up.
func (s stopper) finish(f stopping, deadline time.Time) error {
	if !f.dead && !waitFree(f.lock, deadline) {
		fmt.Fprintf(s.out, "%s (pid %d) did not stop within %s, killing it\n", f.Scenario, f.PID, s.limit)
		// While it is alive, so that children that do not name the root go too.
		killed, err := s.reaperFor(f.pidRecord).KillRunning(f.root, f.PID)
		if err != nil {
			return err
		}
		if !waitFree(f.lock, time.Now().Add(s.reaper.Wait())) {
			return fmt.Errorf("processes %v survived SIGKILL, root %s", killed, f.root)
		}
	}
	if err := s.cleanUp(f.pidRecord); err != nil {
		return fmt.Errorf("clean up %s: %w", f.root, err)
	}
	if f.dead {
		fmt.Fprintf(s.out, "%s (pid %d) had already died, cleaned up %s\n", f.Scenario, f.PID, f.root)
	} else {
		fmt.Fprintf(s.out, "stopped %s (pid %d)\n", f.Scenario, f.PID)
	}
	return nil
}

// cleanUp removes what an ended fixture left. A stable root that another run has
// taken over is that run's: the ended fixture's root is gone.
func (s stopper) cleanUp(r pidRecord) error {
	release, owned, err := stableroot.TryHold(r.root)
	if err != nil || !owned {
		return err
	}
	defer release()
	if now, ok := readRecord(filepath.Join(r.root, pidFileName)); ok && now.PID != r.PID {
		return nil
	}
	return s.reaperFor(r).Remove(r.root)
}

// reaperFor also ends what is left in a detached fixture's session: a child of a
// killed fixture need not name the root and is no longer a descendant.
func (s stopper) reaperFor(r pidRecord) stableroot.Reaper {
	reaper := s.reaper
	if r.Detached {
		reaper.Session = r.PID
	}
	return reaper
}

// lockFree probes with a shared lock, so that two `stop` runs never take each
// other for the fixture.
func lockFree(lock *os.File) bool {
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_SH|syscall.LOCK_NB) != nil {
		return false
	}
	_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	return true
}

func waitFree(lock *os.File, deadline time.Time) bool {
	for ; !lockFree(lock); time.Sleep(stopPoll) {
		if time.Now().After(deadline) {
			return false
		}
	}
	return true
}

func requestStop(root string) error {
	f, err := os.OpenFile(filepath.Join(root, stopFileName), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	// A missing root is a fixture that ended since it was found.
	if os.IsExist(err) || os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return f.Close()
}

// Stop is the `stop` subcommand.
func Stop(target string) error {
	return stopIn(target, os.Stdout)
}

// StopStarted is `stop` for the fixture `start` just ran. One that already
// removed its own root is no error.
func StopStarted(pid int, out io.Writer) error {
	if err := stopIn(strconv.Itoa(pid), out); !errors.Is(err, errNoFixture) {
		return err
	}
	return nil
}

func stopIn(target string, out io.Writer) error {
	worktree, roots, err := lookupScope()
	if err != nil {
		return err
	}
	s := stopper{
		out:    out,
		signal: func(pid int) error { return syscall.Kill(pid, syscall.SIGTERM) },
		limit:  StopLimit,
	}
	return s.stop(target, worktree, roots)
}
