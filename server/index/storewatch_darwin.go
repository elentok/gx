//go:build darwin && cgo

package index

import (
	"errors"
	"sync/atomic"
	"time"

	"github.com/fsnotify/fsevents"
	"github.com/fsnotify/fsnotify"
)

// fseventsLatency coalesces kernel events before they reach us; the watch
// loop debounces on top of it.
const fseventsLatency = 20 * time.Millisecond

// fseventsStartLimit bounds FSEventStreamStart, which has been seen blocking
// for minutes.
const fseventsStartLimit = 5 * time.Second

var errFSEventsStartTimedOut = errors.New("FSEvents stream start timed out")

// fseventsCalls holds the OS calls and the start limit, so tests can replace them.
type fseventsCalls struct {
	start func(*fsevents.EventStream) error
	stop  func(*fsevents.EventStream)
	limit time.Duration
}

var realFSEvents = fseventsCalls{
	start: (*fsevents.EventStream).Start,
	stop:  (*fsevents.EventStream).Stop,
	limit: fseventsStartLimit,
}

// NewStoreWatch watches every directory and file under root.
func NewStoreWatch(root string) (*StoreWatch, error) {
	return newStoreWatch(root, realFSEvents)
}

// NewDirWatch reports changes to the files in dir, and to deeper paths too:
// FSEvents watches the whole tree. It has no fsnotify fallback, because kqueue
// opens an fd per file and a directory like the state dir holds very many.
func NewDirWatch(dir string) (*StoreWatch, error) {
	return newFSEventsWatch(dir, realFSEvents)
}

func newStoreWatch(root string, c fseventsCalls) (*StoreWatch, error) {
	w, err := newFSEventsWatch(root, c)
	if err != nil {
		fb, fbErr := newFSNotifyStoreWatch(root)
		if fb != nil {
			fb.FallbackCause = err
		}
		return fb, fbErr
	}
	return w, nil
}

// stopReading stops es while still reading es.Events: the stream callback sends
// on the unbuffered channel, so a stranded send blocks an OS thread.
func stopReading(es *fsevents.EventStream, stop func(*fsevents.EventStream)) {
	stopped := make(chan struct{})
	go func() {
		stop(es)
		close(stopped)
	}()
	for {
		select {
		case <-es.Events:
		case <-stopped:
			return
		}
	}
}

// startBounded runs the start on its own goroutine and waits at most c.limit.
// Only that goroutine writes es after a timeout; a late success is stopped in
// the background, a late error needs no stop.
func startBounded(es *fsevents.EventStream, c fseventsCalls) error {
	result := make(chan error, 1)
	// Whoever wins this swap owns the outcome, so a result that lands with the
	// timeout is neither lost nor handled twice.
	var claimed atomic.Bool
	go func() {
		err := c.start(es)
		if claimed.CompareAndSwap(false, true) {
			result <- err
		} else if err == nil {
			stopReading(es, c.stop)
		}
	}()
	timer := time.NewTimer(c.limit)
	defer timer.Stop()
	select {
	case err := <-result:
		return err
	case <-timer.C:
		if claimed.CompareAndSwap(false, true) {
			return errFSEventsStartTimedOut
		}
		return <-result
	}
}

func newFSEventsWatch(root string, c fseventsCalls) (*StoreWatch, error) {
	es := &fsevents.EventStream{
		Paths:   []string{root},
		Latency: fseventsLatency,
		Flags:   fsevents.FileEvents | fsevents.WatchRoot,
	}
	if err := startBounded(es, c); err != nil {
		return nil, err
	}
	out := make(chan fsnotify.Event, 64)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case <-done:
				return
			case batch := <-es.Events:
				for _, ev := range batch {
					if inGitDir(ev.Path) {
						continue
					}
					for _, op := range fseventsOps(ev.Flags) {
						select {
						case out <- fsnotify.Event{Name: ev.Path, Op: op}:
						case <-done:
							return
						}
					}
				}
			}
		}
	}()
	return &StoreWatch{
		Events: out,
		// The stream callback sends on the unbuffered es.Events, so a batch that
		// lands after the readers left blocks its GCD thread forever; enough of
		// those starve later streams. Stop the stream while es.Events is still
		// read, then end the reader. The backstop poll in keepFresh covers any
		// event lost on darwin too.
		stop: func() {
			stopReading(es, c.stop)
			close(done)
		},
		rewalk: func() {},
	}, nil
}

// fseventsOps maps FSEvents flags (several can be coalesced into one event)
// to fsnotify ops. A lost-events flag maps to a Write, so the caller rescans.
func fseventsOps(f fsevents.EventFlags) []fsnotify.Op {
	var ops []fsnotify.Op
	if f&fsevents.ItemCreated != 0 {
		ops = append(ops, fsnotify.Create)
	}
	if f&fsevents.ItemRemoved != 0 {
		ops = append(ops, fsnotify.Remove)
	}
	if f&fsevents.ItemRenamed != 0 {
		ops = append(ops, fsnotify.Rename)
	}
	if len(ops) == 0 || f&fsevents.ItemModified != 0 {
		ops = append(ops, fsnotify.Write)
	}
	return ops
}
