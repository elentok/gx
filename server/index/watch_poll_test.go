package index

import (
	"context"
	"sync/atomic"
	"testing"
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

// The start-up steps run between the two: after the watch is armed, so no edit
// goes unseen, and before any poll or watch rescan.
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
