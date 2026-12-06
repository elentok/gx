//go:build darwin && cgo

package index

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fsnotify/fsevents"
	"github.com/fsnotify/fsnotify"
)

// hungLimit is how long a test's start may run before it counts as hung.
const hungLimit = 20 * time.Millisecond

func noopStop(*fsevents.EventStream) {}

func TestStoreWatchFakeStreamReportsTicketsAndDropsGit(t *testing.T) {
	t.Parallel()
	root := "/store"
	stream := make(chan []fsevents.Event)
	w, err := newStoreWatch(root, fseventsCalls{
		start: func(es *fsevents.EventStream) error {
			es.Events = stream
			return nil
		},
		stop:  noopStop,
		limit: time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	stream <- []fsevents.Event{
		{Path: root + "/.git/objects/x", Flags: fsevents.ItemCreated},
		{Path: root + "/epic/01-a.md", Flags: fsevents.ItemCreated},
	}
	// The timeout only bounds a failure; a passing run never waits on it.
	select {
	case ev := <-w.Events:
		if ev.Name != root+"/epic/01-a.md" || ev.Op != fsnotify.Create {
			t.Fatalf("first event = %v, want Create of the ticket file (.git dropped)", ev)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("fake stream event was not forwarded")
	}
}

func TestStoreWatchFallsBackWhenFSEventsCannotStart(t *testing.T) {
	t.Parallel()
	called := false
	testStoreWatchSeesNewFilesAndSkipsGit(t, func(root string) (*StoreWatch, error) {
		return newStoreWatch(root, fseventsCalls{
			start: func(es *fsevents.EventStream) error {
				called = true
				if len(es.Paths) != 1 || es.Paths[0] != root {
					t.Fatalf("FSEvents paths = %v, want [%s]", es.Paths, root)
				}
				return errors.New("failed to start eventstream")
			},
			stop:  noopStop,
			limit: time.Minute,
		})
	})
	if !called {
		t.Fatal("FSEvents start was not attempted")
	}
}

func TestStoreWatchFallsBackWhenFSEventsStartHangs(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	defer close(release)
	var cause error
	testStoreWatchSeesNewFilesAndSkipsGit(t, func(root string) (*StoreWatch, error) {
		type result struct {
			w   *StoreWatch
			err error
		}
		done := make(chan result, 1)
		go func() {
			w, err := newStoreWatch(root, fseventsCalls{
				start: func(*fsevents.EventStream) error {
					<-release
					return errors.New("late failure")
				},
				stop:  noopStop,
				limit: hungLimit,
			})
			done <- result{w, err}
		}()
		select {
		case r := <-done:
			if r.w != nil {
				cause = r.w.FallbackCause
			}
			return r.w, r.err
		case <-time.After(5 * time.Second):
			t.Fatal("newStoreWatch hung on a start that never returns")
			return nil, nil
		}
	})
	if !errors.Is(cause, errFSEventsStartTimedOut) {
		t.Fatalf("FallbackCause = %v, want the start timeout", cause)
	}
}

func TestStoreWatchStopsAStreamThatStartsLate(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		startErr  error
		wantStops int32
	}{
		{"late success is stopped once", nil, 1},
		{"late failure is not stopped", errors.New("late failure"), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			release := make(chan struct{})
			startReturned := make(chan struct{})
			var stops atomic.Int32
			stopped := make(chan struct{}, 1)
			calls := fseventsCalls{
				start: func(es *fsevents.EventStream) error {
					<-release
					defer close(startReturned)
					return tc.startErr
				},
				stop: func(*fsevents.EventStream) {
					stops.Add(1)
					stopped <- struct{}{}
				},
				limit: hungLimit,
			}
			w, err := newFSEventsWatch(t.TempDir(), calls)
			if err == nil {
				w.Close()
				t.Fatal("newFSEventsWatch succeeded on a hung start")
			}
			close(release)
			<-startReturned
			if tc.wantStops == 1 {
				select {
				case <-stopped:
				case <-time.After(5 * time.Second):
					t.Fatal("late stream was not stopped")
				}
			}
			if got := stops.Load(); got != tc.wantStops {
				t.Fatalf("stop ran %d times, want %d", got, tc.wantStops)
			}
		})
	}
}

func TestStoreWatchDirWatchGivesUpOnAHungStart(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	defer close(release)
	w, err := newFSEventsWatch(t.TempDir(), fseventsCalls{
		start: func(*fsevents.EventStream) error {
			<-release
			return nil
		},
		stop:  noopStop,
		limit: hungLimit,
	})
	if !errors.Is(err, errFSEventsStartTimedOut) || w != nil {
		t.Fatalf("got (%v, %v), want the start timeout and no watch", w, err)
	}
}
