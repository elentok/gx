package index

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/testutil"
)

func runKeepFresh(t *testing.T, disable bool) *atomic.Int32 {
	t.Helper()
	idx := New(t.TempDir(), broker.New(1), nil)
	var polls atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		idx.KeepFresh(ctx, WatchConfig{
			PollInterval: 10 * time.Millisecond,
			DisableWatch: disable,
			OnPoll:       func() { polls.Add(1) },
		})
	}()
	t.Cleanup(func() { cancel(); <-done })
	return &polls
}

// holdWatch makes idx's watch constructor block until release, then return what
// start returns.
func holdWatch(idx *Index, start func(string) (*StoreWatch, error)) (release func()) {
	gate := make(chan struct{})
	idx.newWatch = func(root string) (*StoreWatch, error) {
		<-gate
		return start(root)
	}
	return sync.OnceFunc(func() { close(gate) })
}

// fakeWatch is a watch that sends no events and closes closed on Close.
func fakeWatch(closed chan struct{}) func(string) (*StoreWatch, error) {
	return func(string) (*StoreWatch, error) {
		return &StoreWatch{stop: func() { close(closed) }, rewalk: func() {}}, nil
	}
}

func TestKeepFresh_PollsWhileTheWatchStarts(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	idx := New(store, broker.New(1), nil)
	release := holdWatch(idx, NewStoreWatch)
	var changes atomic.Int32
	armed, done := make(chan struct{}), make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		defer close(done)
		idx.KeepFresh(ctx, WatchConfig{
			PollInterval:  10 * time.Millisecond,
			Armed:         armed,
			OnStoreChange: func() { changes.Add(1) },
		})
	}()
	t.Cleanup(func() { release(); cancel(); <-done })

	select {
	case <-armed:
	case <-time.After(5 * time.Second):
		t.Fatal("not reported ready while the watch starts")
	}
	writeSingleFlightTicket(t, store, "open")
	testutil.WaitFor(t, 5*time.Second, "the ticket, by polling", func() bool { return len(idx.Snapshot().Tickets) == 1 })

	release()
	// The watch reports only later writes, and when it is live is not visible.
	var writes int
	testutil.WaitFor(t, 10*time.Second, "a watch event", func() bool {
		writes++
		path := filepath.Join(store, fmt.Sprintf("note-%d", writes))
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		return changes.Load() > 0
	})
}

func TestKeepFresh_ClosesAWatchThatArrivesAfterStop(t *testing.T) {
	t.Parallel()
	idx := New(t.TempDir(), broker.New(1), nil)
	closed, done := make(chan struct{}), make(chan struct{})
	release := holdWatch(idx, fakeWatch(closed))
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		defer close(done)
		idx.KeepFresh(ctx, WatchConfig{})
	}()
	t.Cleanup(func() { release(); cancel(); <-done })

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("KeepFresh did not return while the watch starts")
	}
	release()
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the late watch was not closed")
	}
}

func TestKeepFresh_SlowsThePollWhenTheWatchArrives(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		idx := New(t.TempDir(), broker.New(1), nil)
		release := holdWatch(idx, fakeWatch(make(chan struct{})))
		var polls atomic.Int32
		done := make(chan struct{})
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			defer close(done)
			idx.KeepFresh(ctx, WatchConfig{OnPoll: func() { polls.Add(1) }})
		}()
		defer func() { release(); cancel(); <-done }()

		time.Sleep(2*DefaultPollInterval + time.Second)
		synctest.Wait()
		if n := polls.Load(); n != 2 {
			t.Fatalf("while the watch starts: %d polls, want 2", n)
		}
		before := idx.Generation()
		release()
		synctest.Wait()
		if scans := idx.Generation() - before; scans != 1 {
			t.Fatalf("on arrival: %d scans, want 1", scans)
		}
		time.Sleep(2*watchedPollInterval + time.Second)
		synctest.Wait()
		if n := polls.Load() - 2; n != 2 {
			t.Fatalf("with the watch: %d polls, want 2", n)
		}
	})
}

// The start-up steps run between the two: after KeepFresh is ready and before
// any poll or watch rescan.
func TestKeepFresh_ArmsTheWatchThenHoldsRescans(t *testing.T) {
	t.Parallel()
	idx := New(t.TempDir(), broker.New(1), nil)
	var polls atomic.Int32
	armed, hold, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		defer close(done)
		idx.KeepFresh(ctx, WatchConfig{
			PollInterval: time.Millisecond,
			Armed:        armed,
			Hold:         hold,
			OnPoll:       func() { polls.Add(1) },
		})
	}()
	t.Cleanup(func() { cancel(); <-done })

	select {
	case <-armed:
	case <-time.After(5 * time.Second):
		t.Fatal("the watch was not reported armed while held")
	}
	time.Sleep(50 * time.Millisecond) // negative wait: a gate that leaks would have polled by now
	if n, gen := polls.Load(), idx.Generation(); n != 0 || gen != 0 {
		t.Fatalf("while held: %d polls, %d scans; want none", n, gen)
	}
	close(hold)
	testutil.WaitFor(t, 5*time.Second, "a poll after the hold", func() bool { return polls.Load() > 0 })
}

func TestKeepFresh_OnPollRunsEachTickWhenWatchIsDisabled(t *testing.T) {
	t.Parallel()
	polls := runKeepFresh(t, true)
	testutil.WaitFor(t, 5*time.Second, "several polls", func() bool { return polls.Load() >= 3 })
}

func TestKeepFresh_OnPollRunsEachTickWithALiveWatch(t *testing.T) {
	t.Parallel()
	polls := runKeepFresh(t, false)
	testutil.WaitFor(t, 5*time.Second, "several polls", func() bool { return polls.Load() >= 3 })
}
