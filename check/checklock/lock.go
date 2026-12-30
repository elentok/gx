// Package checklock is the lock that decides which check runs may test at the
// same time.
package checklock

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/elentok/gx/syshealth"
)

// The check lock serializes `gx check --full` runs that run the test kind.
//
// Mechanism: a flock(2) on a file in the state dir, not a lease. The kernel
// drops the lock when the holder dies, however it dies, so no stale-lease
// timeout or heartbeat is needed. The holder file and the waiting files are
// only information for the user and the server; the flock decides who runs.
const (
	checkLockName   = "check-full.lock"
	checkIntentName = "check-full.intent.lock"
	checkHolderName = "check-full.holder"
	checkWaitingDir = "check-waiting"
)

// sharedSlotNames are the files a shared holder locks one of, so their number is
// the limit of runs that test at once. They are in the waiting dir because a
// sandboxed session may create files only there.
var sharedSlotNames = [2]string{checkWaitingDir + "/slot-0", checkWaitingDir + "/slot-1"}

// slotPoll is the pause between tries: flock cannot block on either of two files.
const slotPoll = 20 * time.Millisecond

type holder struct {
	PID int    `json:"pid"`
	Run string `json:"run"`
}

// Waiting is the live state of a run that waits for the check lock.
type Waiting struct {
	PID    int    `json:"pid"`
	HeldBy string `json:"held_by"` // run id of the holder, empty when unknown
	Since  string `json:"since"`   // RFC3339
	// Root is the worktree the waiting run checks; the server maps it to the
	// claimed ticket working there.
	Root string `json:"root,omitempty"`
}

// LockMode is how a run holds the check lock.
type LockMode int

const (
	// LockExclusive runs alone: it waits for every holder and keeps the intent
	// lock until it releases.
	LockExclusive LockMode = iota
	// LockShared runs together with one other shared holder at most.
	LockShared
)

// FullLock is a held check lock.
type FullLock struct {
	stateDir string
	mode     LockMode
	f        *os.File
	intent   *os.File // held by an exclusive holder only
	slot     *os.File // held by a shared holder only
	// Waited is how long acquiring took; zero when the lock was free.
	Waited time.Duration
}

// waitSeq makes the waiting file of each acquire unique within a process.
var waitSeq atomic.Int64

// AcquireFullLock takes the check lock in stateDir, waiting for the holders.
// Both modes first take the intent lock (blocking), so a stream of new shared
// holders cannot starve an exclusive waiter: flock gives a waiting writer no
// priority. A shared holder drops the intent lock once it holds the check lock
// and a slot.
// While it waits it prints a line to wait (nil means none), clears it when done
// and keeps a waiting file in stateDir for readers. root is the worktree the
// run checks, recorded in the waiting file.
func AcquireFullLock(stateDir, root string, mode LockMode, wait io.Writer) (*FullLock, error) {
	return AcquireFullLockOnBusy(stateDir, root, mode, wait, nil)
}

// AcquireFullLockOnBusy is AcquireFullLock with onBusy, called once when the
// first try finds a lock held.
func AcquireFullLockOnBusy(stateDir, root string, mode LockMode, wait io.Writer, onBusy func()) (*FullLock, error) {
	return acquire(&waiter{stateDir: stateDir, root: root, wait: wait, onBusy: onBusy}, mode)
}

// ErrInterrupted ends a wait whose stop channel closed.
var ErrInterrupted = errors.New("interrupted")

// AcquireSharedLock is a shared AcquireFullLock whose wait ends with
// ErrInterrupted once stop closes. A blocking flock cannot be cancelled, so with
// a stop channel it polls. Only shared holders may: a polling exclusive waiter
// would be starved. A nil stop keeps the blocking wait.
func AcquireSharedLock(stateDir, root string, wait io.Writer, stop <-chan struct{}) (*FullLock, error) {
	return acquire(&waiter{stateDir: stateDir, root: root, wait: wait, stop: stop}, LockShared)
}

func acquire(w *waiter, mode LockMode) (*FullLock, error) {
	if err := os.MkdirAll(filepath.Join(w.stateDir, checkWaitingDir), 0o755); err != nil {
		return nil, err
	}
	defer w.done()

	intent, err := w.flock(checkIntentName, syscall.LOCK_EX)
	if err != nil {
		return nil, err
	}
	how := syscall.LOCK_EX
	if mode == LockShared {
		how = syscall.LOCK_SH
	}
	f, err := w.flock(checkLockName, how)
	if err != nil {
		intent.Close()
		return nil, err
	}
	l := &FullLock{stateDir: w.stateDir, mode: mode, f: f}
	if mode == LockShared {
		l.slot, err = w.anySlot()
		intent.Close()
		if err != nil {
			f.Close()
			return nil, err
		}
	} else {
		l.intent = intent
	}
	l.Waited = w.waited()
	return l, nil
}

// waiter opens and locks the lock files, and shows the wait the first time a
// lock is busy.
type waiter struct {
	stateDir, root string
	wait           io.Writer
	start          time.Time
	file           string
	onBusy         func()
	stop           <-chan struct{}
}

// flock opens name in the state dir and locks it with its own descriptor.
func (w *waiter) flock(name string, how int) (*os.File, error) {
	f, err := openLockFile(filepath.Join(w.stateDir, name))
	if err != nil {
		return nil, err
	}
	err = syscall.Flock(int(f.Fd()), how|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		if err = w.begin(); err == nil {
			err = w.block(f, how)
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// block waits until f is locked, or until w.stop closes.
func (w *waiter) block(f *os.File, how int) error {
	if w.stop == nil {
		return syscall.Flock(int(f.Fd()), how)
	}
	for {
		if err := w.pause(); err != nil {
			return err
		}
		err := syscall.Flock(int(f.Fd()), how|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return err
		}
	}
}

// pause sleeps between two tries of a polling wait.
func (w *waiter) pause() error {
	select {
	case <-w.stop:
		return ErrInterrupted
	case <-time.After(slotPoll):
		return nil
	}
}

// anySlot locks whichever shared slot is free, waiting while none is.
func (w *waiter) anySlot() (slot *os.File, err error) {
	var files [len(sharedSlotNames)]*os.File
	defer func() {
		for _, f := range files {
			if f != nil && f != slot {
				f.Close()
			}
		}
	}()
	for i, name := range sharedSlotNames {
		if files[i], err = openLockFile(filepath.Join(w.stateDir, name)); err != nil {
			return nil, err
		}
	}
	for {
		for _, f := range files {
			err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
			if err == nil {
				return f, nil
			}
			if !errors.Is(err, syscall.EWOULDBLOCK) {
				return nil, err
			}
		}
		if err := w.begin(); err != nil {
			return nil, err
		}
		if err := w.pause(); err != nil {
			return nil, err
		}
	}
}

// openLockFile opens a lock file read-only: flock needs no write access, and a
// sandboxed session may only open the files the server created for it. A
// missing file is created.
func openLockFile(path string) (*os.File, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return os.OpenFile(path, os.O_CREATE|os.O_RDONLY, 0o600)
	}
	return f, err
}

// EnsureFullLockFiles creates the lock files and the waiting dir in stateDir
// before a sandboxed run may need them.
func EnsureFullLockFiles(stateDir string) error {
	if err := os.MkdirAll(filepath.Join(stateDir, checkWaitingDir), 0o755); err != nil {
		return err
	}
	for _, name := range append([]string{checkLockName, checkIntentName}, sharedSlotNames[:]...) {
		f, err := openLockFile(filepath.Join(stateDir, name))
		if err != nil {
			return err
		}
		f.Close()
	}
	return nil
}

// WaitingDir is the dir a waiting run writes its waiting file to.
func WaitingDir(stateDir string) string { return filepath.Join(stateDir, checkWaitingDir) }

// begin starts the wait display once.
func (w *waiter) begin() error {
	if w.file != "" {
		return nil
	}
	held := readHolder(w.stateDir)
	by := "another run"
	if held.Run != "" {
		by = "run " + held.Run
	}
	if w.wait != nil {
		fmt.Fprintf(w.wait, "check: waiting for the check lock held by %s", by)
	}
	w.start = time.Now()
	name := fmt.Sprintf("%d-%d.json", os.Getpid(), waitSeq.Add(1))
	data, _ := json.Marshal(Waiting{PID: os.Getpid(), HeldBy: held.Run, Since: w.start.UTC().Format(time.RFC3339), Root: w.root})
	path := filepath.Join(w.stateDir, checkWaitingDir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	w.file = path
	if w.onBusy != nil {
		w.onBusy()
	}
	return nil
}

// done clears the wait display, if one was shown.
func (w *waiter) done() {
	if w.file == "" {
		return
	}
	os.Remove(w.file)
	if w.wait != nil {
		fmt.Fprint(w.wait, clearLine)
	}
}

const clearLine = "\r\x1b[K"

// oneLine is the writer OneLine returns.
type oneLine struct {
	mu      sync.Mutex
	w       io.Writer
	waiting int
}

// OneLine is a wait writer for acquires that run at once: they show one line
// together, cleared when the last of them ends its wait.
func OneLine(w io.Writer) io.Writer { return &oneLine{w: w} }

// Write takes the two writes of a waiter: its line and clearLine.
func (o *oneLine) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	clearing := string(p) == clearLine
	if clearing {
		o.waiting--
	} else {
		o.waiting++
	}
	if clearing && o.waiting > 0 || !clearing && o.waiting > 1 {
		return len(p), nil
	}
	return o.w.Write(p)
}

func (w *waiter) waited() time.Duration {
	if w.file == "" {
		return 0
	}
	return time.Since(w.start)
}

// SetRun records which run holds the lock, for the lines waiters print. With
// several shared holders it names any one of them.
func (l *FullLock) SetRun(run string) {
	data, _ := json.Marshal(holder{PID: os.Getpid(), Run: run})
	_ = os.WriteFile(filepath.Join(l.stateDir, checkHolderName), data, 0o644)
}

// Release gives the lock up: the check lock first, the intent lock after it.
// A shared release removes the holder file only if it names this process.
func (l *FullLock) Release() {
	path := filepath.Join(l.stateDir, checkHolderName)
	if l.mode == LockExclusive || readHolderFile(path).PID == os.Getpid() {
		os.Remove(path)
	}
	l.f.Close()
	if l.slot != nil {
		l.slot.Close()
	}
	if l.intent != nil {
		l.intent.Close()
	}
}

// readHolder returns the recorded holder, or the zero value when the file is
// missing or names a process that is gone (a stale file of a killed run).
func readHolder(stateDir string) holder {
	h := readHolderFile(filepath.Join(stateDir, checkHolderName))
	if !syshealth.PidAlive(h.PID) {
		return holder{}
	}
	return h
}

// readHolderFile parses the holder file; the zero value when it is unreadable.
func readHolderFile(path string) holder {
	var h holder
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &h) != nil {
		return holder{}
	}
	return h
}

// ReadWaiting returns the runs that wait for the check lock right now. A file
// whose process is gone (a killed waiter) is not returned and is removed.
func ReadWaiting(stateDir string) []Waiting {
	dir := filepath.Join(stateDir, checkWaitingDir)
	entries, _ := os.ReadDir(dir)
	var out []Waiting
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		var w Waiting
		data, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(data, &w) != nil {
			continue // unreadable or half written: not accepted, not removed
		}
		if syshealth.PidAlive(w.PID) {
			out = append(out, w)
		} else {
			os.Remove(path)
		}
	}
	return out
}
