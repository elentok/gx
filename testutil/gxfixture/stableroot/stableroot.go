// Package stableroot claims the fixture's root dir: a new random one, or the one
// fixed dir that screen checks share so the app shows the same paths every run.
package stableroot

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/elentok/gx/server/lifecycle"
	"github.com/elentok/gx/testutil"
)

// Base is where screen checks keep the stable root. It is not $TMPDIR, which
// differs between callers.
const Base = "/tmp"

// dirName keeps the gxf prefix, which `stop` and `open` glob for.
const dirName = "gxf-stable"

const (
	lockPoll    = 200 * time.Millisecond
	reapTimeout = 10 * time.Second
)

// Claim returns the fixture's root, with symlinks resolved: claude slugs
// transcripts by the real path, and /tmp is a symlink on macOS.
//
// An empty stableBase gives a new random dir. Otherwise the root is one fixed,
// empty dir under stableBase, held until release is called. While another
// process holds it, Claim calls waiting once and blocks until ctx ends.
// The caller removes the root before it calls release.
func Claim(ctx context.Context, stableBase string, waiting func()) (root string, release func(), err error) {
	if stableBase == "" {
		dir, err := testutil.ShortTempDir("gxf")
		if err != nil {
			return "", nil, err
		}
		root, err = filepath.EvalSymlinks(dir)
		return root, func() {}, err
	}
	base, err := filepath.EvalSymlinks(stableBase)
	if err != nil {
		return "", nil, err
	}
	root = filepath.Join(base, dirName)
	lock, err := openLock(root)
	if err != nil {
		return "", nil, err
	}
	err = acquire(ctx, lock, waiting)
	if err == nil {
		err = reset(root)
	}
	if err != nil {
		_ = lock.Close()
		return "", nil, err
	}
	return root, func() { _ = lock.Close() }, nil
}

// acquire polls, as a blocking flock cannot be cancelled by ctx.
func acquire(ctx context.Context, lock *os.File, waiting func()) error {
	for first := true; ; first = false {
		err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return err
		}
		if first {
			waiting()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(lockPoll):
		}
	}
}

// reset leaves root as an empty dir. One that exists was left by a killed run,
// whose processes would go on writing into it.
func reset(root string) error {
	if _, err := os.Lstat(root); err == nil {
		if err := (Reaper{}).Remove(root); err != nil {
			return err
		}
	}
	return os.Mkdir(root, 0o700)
}

// TryHold takes the stable root's lock without waiting, so that no other run can
// claim root until release is called. owned is false when another run has it.
// Any other root belongs to its own run only and is always owned.
func TryHold(root string) (release func(), owned bool, err error) {
	if filepath.Base(root) != dirName {
		return func() {}, true, nil
	}
	lock, err := openLock(root)
	if err != nil {
		return nil, false, err
	}
	err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		_ = lock.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			err = nil
		}
		return nil, false, err
	}
	return func() { _ = lock.Close() }, true, nil
}

// openLock opens the stable root's lock, which sits beside it. The file is never
// removed: a waiter would hold a lock on the unlinked file while the next run
// locks a new one.
func openLock(root string) (*os.File, error) {
	return os.OpenFile(root+".lock", os.O_CREATE|os.O_RDWR, 0o600)
}

// Reaper ends what a fixture left under its root. The zero value sends SIGKILL.
type Reaper struct {
	Kill    func(pid int)
	Timeout time.Duration
	// Session, when not 0, also ends every process of that session.
	Session int
}

// Wait is how long a killed process gets to go.
func (r Reaper) Wait() time.Duration {
	if r.Timeout == 0 {
		return reapTimeout
	}
	return r.Timeout
}

// KillRunning kills, once, every process of root and returns their pids. A
// fixture pid that is still alive (0: none) adds it and its descendants, which
// need not name the root.
func (r Reaper) KillRunning(root string, fixture int) ([]int, error) {
	// A server started with --gx does not name the root.
	server, _ := lifecycle.LockHeldBy(filepath.Join(root, "state", "gx"))
	inSession := func(pid int) bool {
		if r.Session == 0 {
			return false
		}
		sid, err := unix.Getsid(pid)
		return err == nil && sid == r.Session
	}
	found, err := running(root, server, fixture, inSession)
	if err != nil {
		return nil, err
	}
	for _, pid := range found {
		if r.Kill != nil {
			r.Kill(pid)
		} else {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	}
	return found, nil
}

// Running lists the processes that leftovers picks among those running now.
// server, when not 0, is a process of root that does not name it.
func Running(root string, server int) ([]int, error) {
	return running(root, server, 0, func(int) bool { return false })
}

func running(root string, server, fixture int, inSession func(pid int) bool) ([]int, error) {
	ps := exec.Command("/bin/ps", "-axww", "-o", "pid=,ppid=,command=")
	ps.Env = []string{}
	out, err := ps.Output()
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}
	return leftovers(string(out), root, server, os.Getpid(), fixture, inSession), nil
}

// Remove kills every process of root, waits for them to go and removes root,
// which may already be gone. root has its symlinks resolved, as Claim returns it.
func (r Reaper) Remove(root string) error {
	for deadline := time.Now().Add(r.Wait()); ; time.Sleep(50 * time.Millisecond) {
		left, err := r.KillRunning(root, 0)
		if err != nil {
			return err
		}
		if len(left) == 0 {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("processes under %s survived SIGKILL: %v", root, left)
		}
	}
	testutil.MakeWritable(root)
	return os.RemoveAll(root)
}

// leftovers picks from the ps output every process naming root or being server
// or fixture or being in the fixture's session, and their descendants, never
// self or its ancestors.
func leftovers(ps, root string, server, self, fixture int, inSession func(pid int) bool) []int {
	parents, children := map[int]int{}, map[int][]int{}
	var found []int
	for line := range strings.SplitSeq(ps, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		if err1 != nil || err2 != nil {
			continue
		}
		parents[pid] = ppid
		children[ppid] = append(children[ppid], pid)
		if pid == server || pid == fixture || strings.Contains(line, root+"/") || inSession(pid) {
			found = append(found, pid)
		}
	}
	for i := 0; i < len(found); i++ {
		for _, child := range children[found[i]] {
			if !slices.Contains(found, child) {
				found = append(found, child)
			}
		}
	}
	for pid := self; pid > 1; pid = parents[pid] {
		found = slices.DeleteFunc(found, func(p int) bool { return p == pid })
	}
	return found
}
