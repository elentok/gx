package schema

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"
)

// ticketLockTimeout is a var so tests can shorten it.
var ticketLockTimeout = 10 * time.Second

// SetLockTimeoutForTest shortens the lock wait and returns a restore func.
func SetLockTimeoutForTest(d time.Duration) (restore func()) {
	old := ticketLockTimeout
	ticketLockTimeout = d
	return func() { ticketLockTimeout = old }
}

// LockTicket takes an exclusive per-ticket lock on a sidecar "<path>.lock" file
// and returns its unlock func. Every read-modify-write of a ticket file must
// hold it, so a fork parent's full-content write can't overwrite its child's
// concurrent `claimed`.
//
// The lock is a flock, not the file's existence, so the kernel drops it when the
// holder dies: a SIGKILLed server must not block the ticket for its successor.
func LockTicket(path string) (unlock func(), err error) {
	lockPath := path + ".lock"
	deadline := time.Now().Add(ticketLockTimeout)

	for {
		f, err := tryFlock(lockPath)
		if err != nil {
			return nil, fmt.Errorf("acquiring ticket lock at %s: %w", lockPath, err)
		}
		if f != nil {
			// Remove while still held, so nobody else's file can be the one removed.
			return func() { os.Remove(lockPath); f.Close() }, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("timed out waiting for ticket lock at %s", lockPath)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// tryFlock returns the locked file at path, or nil when another holds it.
func tryFlock(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		f.Close()
		return nil, nil
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	// The last holder may have removed the file between the open and the flock,
	// and a lock on an unlinked file excludes nobody.
	locked, lockedErr := f.Stat()
	named, namedErr := os.Stat(path)
	if lockedErr != nil || namedErr != nil || !os.SameFile(locked, named) {
		f.Close()
		return nil, nil
	}
	return f, nil
}
