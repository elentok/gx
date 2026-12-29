// Package fixturectl finds the fixtures that are up and acts on them: the pid
// and output files each one keeps in its root dir, and the `stop`, `open` and
// `replace-question` subcommands that read them.
package fixturectl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/elentok/gx/testutil/gxfixture/output"
)

const (
	// pidFileName sits in the fixture's root dir while it runs.
	pidFileName = "fixture.pid"
	// lockFileName is locked by the fixture for its whole life.
	lockFileName = "fixture.lock"
	// stopFileName carries a shutdown request to the fixture that owns teardown.
	stopFileName = "stop.request"
	// outputFileName holds the fixture's output JSON, secrets included, from
	// the moment its server answers until the root dir is removed.
	outputFileName = "output.json"

	// openTimeout covers a fixture that is still building and seeding.
	openTimeout = 5 * time.Minute
	openPoll    = 200 * time.Millisecond
)

// pidRecord is the pid file's content: enough to match a fixture by scenario
// name or pid, and to tell whose worktree it belongs to.
type pidRecord struct {
	PID      int    `json:"pid"`
	Scenario string `json:"scenario"`
	Worktree string `json:"worktree"`
	StopFile bool   `json:"stop_file,omitempty"`
	// Detached marks a fixture of `start`, which leads a session of its own. A
	// direct-form fixture's session holds its caller.
	Detached bool `json:"detached,omitempty"`
	// root is the dir the record was read from.
	root string
}

// held keeps each fixture lock open, and so locked, until the process exits:
// a free lock is how `stop` knows the fixture ended.
var held []*os.File

func holdLock(root string) error {
	f, err := os.OpenFile(filepath.Join(root, lockFileName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return fmt.Errorf("lock %s: %w", f.Name(), err)
	}
	held = append(held, f)
	return nil
}

// WritePidFile locks the fixture's root, records the fixture in it and returns
// the remover of the record.
func WritePidFile(root, scenario string, stopFile, detached bool) (remove func(), err error) {
	// Before the record, so that every record has a lock.
	if err := holdLock(root); err != nil {
		return nil, err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(pidRecord{PID: os.Getpid(), Scenario: scenario, Worktree: cwd, StopFile: stopFile, Detached: detached})
	if err != nil {
		return nil, err
	}
	path := filepath.Join(root, pidFileName)
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return nil, err
	}
	return func() { _ = os.Remove(path) }, nil
}

// WriteOutput saves res in the fixture's root dir for `open`. It renames the
// file into place, so a waiting reader never sees half of it.
func WriteOutput(root string, res output.Output) error {
	b, err := json.Marshal(res)
	if err != nil {
		return err
	}
	path := filepath.Join(root, outputFileName)
	if err := os.WriteFile(path+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

func readRecord(file string) (pidRecord, bool) {
	var r pidRecord
	b, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(b, &r) != nil || r.PID == 0 {
		return r, false
	}
	return r, true
}

var errNoFixture = errors.New("no running fixture matches")

// matches returns the fixtures under roots matching target (a scenario name or
// a pid) that were started from worktree. It refuses when the only matches
// belong to another worktree, so one session never touches a sibling's fixture.
func matches(verb, target, worktree string, roots []string) ([]pidRecord, error) {
	var ours, others []pidRecord
	for _, root := range roots {
		files, _ := filepath.Glob(filepath.Join(root, "gxf*", pidFileName))
		for _, file := range files {
			r, ok := readRecord(file)
			if !ok || (r.Scenario != target && strconv.Itoa(r.PID) != target) {
				continue
			}
			r.root = filepath.Dir(file)
			if r.Worktree == worktree {
				ours = append(ours, r)
			} else {
				others = append(others, r)
			}
		}
	}
	if len(ours) == 0 {
		if len(others) > 0 {
			return nil, fmt.Errorf("refusing to %s %q (pid %d): it belongs to the worktree %s, not %s", verb, target, others[0].PID, others[0].Worktree, worktree)
		}
		return nil, fmt.Errorf("%w %q", errNoFixture, target)
	}
	return ours, nil
}

// WatchStop cancels the fixture when a stop request arrives. The returned
// function waits for the watcher to exit before the fixture removes its root.
func WatchStop(ctx context.Context, root string, cancelFixture context.CancelFunc) (func(), error) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	if err := watcher.Add(root); err != nil {
		_ = watcher.Close()
		return nil, err
	}
	path := filepath.Join(root, stopFileName)
	ctx, cancelWatch := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer watcher.Close()
		for {
			select {
			case <-ctx.Done():
				return
			case event, ok := <-watcher.Events:
				if !ok {
					return
				}
				if event.Name != path || !event.Has(fsnotify.Create) {
					continue
				}
			case _, ok := <-watcher.Errors:
				if !ok {
					return
				}
				// A lost event (such as queue overflow) can leave a request on disk.
				if _, err := os.Stat(path); err != nil {
					continue
				}
			}
			cancelFixture()
			return
		}
	}()
	return func() {
		cancelWatch()
		<-done
	}, nil
}

// isDead reports whether the fixture of root ended without removing it. A root
// with no lock file counts as live.
func isDead(root string) bool {
	lock, err := os.Open(filepath.Join(root, lockFileName))
	if err != nil {
		return false
	}
	defer lock.Close()
	return lockFree(lock)
}

func diedError(r pidRecord) error {
	return fmt.Errorf("fixture %s (pid %d) died; run `gxfixture stop %d` to clean it up", r.Scenario, r.PID, r.PID)
}

// liveMatches is matches for the verbs that need a running server. `stop` must
// keep seeing the dead ones.
func liveMatches(verb, target, worktree string, roots []string) ([]pidRecord, error) {
	found, err := matches(verb, target, worktree, roots)
	if err != nil {
		return nil, err
	}
	var live []pidRecord
	var died []error
	for _, r := range found {
		if isDead(r.root) {
			died = append(died, diedError(r))
		} else {
			live = append(live, r)
		}
	}
	if len(live) == 0 {
		return nil, errors.Join(died...)
	}
	return live, nil
}

// findFixture returns the output of the one matching live fixture. A fixture
// that is still seeding has no output file yet: pause is called between looks
// until the file appears, the fixture ends or timeout passes.
func findFixture(verb, target, worktree string, roots []string, timeout time.Duration, pause func()) (output.Output, error) {
	_, res, err := findFixtureRoot(verb, target, worktree, roots, timeout, pause)
	return res, err
}

// findFixtureRoot is findFixture that also gives the fixture's root dir.
func findFixtureRoot(verb, target, worktree string, roots []string, timeout time.Duration, pause func()) (root string, res output.Output, err error) {
	found, err := liveMatches(verb, target, worktree, roots)
	if err != nil {
		return "", res, err
	}
	if len(found) > 1 {
		pids := make([]string, len(found))
		for i, r := range found {
			pids[i] = strconv.Itoa(r.PID)
		}
		return "", res, fmt.Errorf("several fixtures match %q; pass one of the pids: %s", target, strings.Join(pids, ", "))
	}
	r := found[0]
	deadline := time.Now().Add(timeout)
	for {
		b, err := os.ReadFile(filepath.Join(r.root, outputFileName))
		if err == nil {
			return r.root, res, json.Unmarshal(b, &res)
		}
		if !os.IsNotExist(err) {
			return "", res, err
		}
		if _, err := os.Stat(filepath.Join(r.root, pidFileName)); err != nil {
			return "", res, fmt.Errorf("fixture %s (pid %d) ended before it was ready", r.Scenario, r.PID)
		}
		if isDead(r.root) {
			return "", res, diedError(r)
		}
		if time.Now().After(deadline) {
			return "", res, fmt.Errorf("fixture %s (pid %d) is not ready after %s", r.Scenario, r.PID, timeout)
		}
		pause()
	}
}

// lookupScope is the caller's worktree and the temp dirs ShortTempDir may have used.
func lookupScope() (worktree string, roots []string, err error) {
	worktree, err = os.Getwd()
	if err != nil {
		return "", nil, err
	}
	roots = []string{"/tmp"}
	// Listing /tmp twice would find every fixture twice and make `open` ambiguous.
	if tmp := filepath.Clean(os.TempDir()); tmp != "/tmp" {
		roots = append(roots, tmp)
	}
	return worktree, roots, nil
}
