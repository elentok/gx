package projects

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/migratefail"
	"github.com/fsnotify/fsnotify"
)

type countingBack struct{ failures atomic.Int32 }

func (b *countingBack) FailuresChanged() { b.failures.Add(1) }
func (b *countingBack) ProgressChanged() {}

type failuresLoop struct {
	dir    string
	back   *countingBack
	events chan fsnotify.Event
	tick   chan time.Time
}

func startFailuresLoop(t *testing.T, dir string) *failuresLoop {
	t.Helper()
	back := &countingBack{}
	m := NewMigrator(func() Env { return Env{StateDir: dir} }, slog.New(slog.NewTextHandler(io.Discard, nil)), back)
	l := &failuresLoop{dir: dir, back: back, events: make(chan fsnotify.Event), tick: make(chan time.Time)}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); m.watchFailures(ctx, l.events, l.tick) }()
	t.Cleanup(func() { cancel(); <-done })
	return l
}

func (l *failuresLoop) waitAnnounces(t *testing.T, want int32) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for l.back.failures.Load() < want {
		if time.Now().After(deadline) {
			t.Fatalf("announces = %d, want %d", l.back.failures.Load(), want)
		}
		<-time.After(time.Millisecond)
	}
}

// settle delivers a sentinel event the loop ignores, so every earlier send was
// handled before the caller counts announces.
func (l *failuresLoop) settle() { l.events <- fsnotify.Event{Name: "unrelated"} }

func recordAndClear(t *testing.T, dir string) {
	t.Helper()
	if err := migratefail.Record(dir, "p", "boom"); err != nil {
		t.Fatal(err)
	}
	if err := migratefail.Clear(dir, "p"); err != nil {
		t.Fatal(err)
	}
}

// Seam: a record write and a clear back to the earlier bytes, seen only after
// both, still announces.
func TestKeepFailuresWatched_RecordThenClearSeenLateIsAnnounced(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	recordAndClear(t, dir)
	l := startFailuresLoop(t, dir)
	l.waitAnnounces(t, 1)

	recordAndClear(t, dir)
	l.events <- fsnotify.Event{Name: migratefail.Path(dir)}
	l.settle()
	if got := l.back.failures.Load(); got != 2 {
		t.Fatalf("announces = %d, want 2", got)
	}
}

// Seam: a change with no file event is seen on the next tick, and a tick with no
// change announces nothing.
func TestKeepFailuresWatched_BackstopSeesALostEvent(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := migratefail.Record(dir, "p", "boom"); err != nil {
		t.Fatal(err)
	}
	l := startFailuresLoop(t, dir)
	l.waitAnnounces(t, 1)

	l.tick <- time.Now()
	l.settle()
	if got := l.back.failures.Load(); got != 1 {
		t.Fatalf("announces after an idle tick = %d, want 1", got)
	}

	if err := migratefail.Clear(dir, "p"); err != nil {
		t.Fatal(err)
	}
	l.tick <- time.Now()
	l.settle()
	if got := l.back.failures.Load(); got != 2 {
		t.Fatalf("announces after a lost event = %d, want 2", got)
	}
}
