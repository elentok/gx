// Package fixturectl finds the fixtures that are up and acts on them: the pid
// and output files each one keeps in its root dir, and the `stop`, `open` and
// `replace-question` subcommands that read them.
package fixturectl

import (
	"context"
	"encoding/json"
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
	// root is the dir the record was read from.
	root string
}

// WritePidFile records the fixture in its root dir and returns the remover.
func WritePidFile(root, scenario string, stopFile bool) (remove func(), err error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(pidRecord{PID: os.Getpid(), Scenario: scenario, Worktree: cwd, StopFile: stopFile})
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

// matches returns the fixtures under roots matching target (a scenario name or
// a pid) that were started from worktree. It refuses when the only matches
// belong to another worktree, so one session never touches a sibling's fixture.
func matches(verb, target, worktree string, roots []string) ([]pidRecord, error) {
	var ours, others []pidRecord
	for _, root := range roots {
		files, _ := filepath.Glob(filepath.Join(root, "gxf*", pidFileName))
		for _, file := range files {
			b, err := os.ReadFile(file)
			if err != nil {
				continue
			}
			var r pidRecord
			if json.Unmarshal(b, &r) != nil || r.PID == 0 {
				continue
			}
			if r.Scenario != target && strconv.Itoa(r.PID) != target {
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
		return nil, fmt.Errorf("no running fixture matches %q", target)
	}
	return ours, nil
}

// stopFixture asks every matching fixture to shut down. Older fixtures only
// understand SIGTERM.
func stopFixture(target, worktree string, roots []string, signal func(pid int) error) error {
	found, err := matches("stop", target, worktree, roots)
	if err != nil {
		return err
	}
	for _, r := range found {
		if r.StopFile {
			if err := requestStop(r.root); err != nil {
				return fmt.Errorf("request stop for %s (pid %d): %w", r.Scenario, r.PID, err)
			}
			fmt.Printf("requested stop for %s (pid %d)\n", r.Scenario, r.PID)
			continue
		}
		if err := signal(r.PID); err != nil {
			return fmt.Errorf("stop pid %d: %w", r.PID, err)
		}
		fmt.Printf("stopped %s (pid %d)\n", r.Scenario, r.PID)
	}
	return nil
}

func requestStop(root string) error {
	f, err := os.OpenFile(filepath.Join(root, stopFileName), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if os.IsExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return f.Close()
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

// findFixture returns the output of the one matching fixture. A fixture that is
// still seeding has no output file yet: pause is called between looks until the
// file appears, the fixture ends or timeout passes.
func findFixture(verb, target, worktree string, roots []string, timeout time.Duration, pause func()) (output.Output, error) {
	var res output.Output
	found, err := matches(verb, target, worktree, roots)
	if err != nil {
		return res, err
	}
	if len(found) > 1 {
		pids := make([]string, len(found))
		for i, r := range found {
			pids[i] = strconv.Itoa(r.PID)
		}
		return res, fmt.Errorf("several fixtures match %q; pass one of the pids: %s", target, strings.Join(pids, ", "))
	}
	r := found[0]
	deadline := time.Now().Add(timeout)
	for {
		b, err := os.ReadFile(filepath.Join(r.root, outputFileName))
		if err == nil {
			return res, json.Unmarshal(b, &res)
		}
		if !os.IsNotExist(err) {
			return res, err
		}
		if _, err := os.Stat(filepath.Join(r.root, pidFileName)); err != nil {
			return res, fmt.Errorf("fixture %s (pid %d) ended before it was ready", r.Scenario, r.PID)
		}
		if time.Now().After(deadline) {
			return res, fmt.Errorf("fixture %s (pid %d) is not ready after %s", r.Scenario, r.PID, timeout)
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

// Stop is the `stop` subcommand.
func Stop(target string) error {
	worktree, roots, err := lookupScope()
	if err != nil {
		return err
	}
	return stopFixture(target, worktree, roots, func(pid int) error { return syscall.Kill(pid, syscall.SIGTERM) })
}
