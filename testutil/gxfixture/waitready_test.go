package main

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func shrinkReady(t *testing.T, limit time.Duration) {
	t.Helper()
	oldLimit, oldStep := readyLimit, readyStep
	readyLimit, readyStep = limit, 5*time.Millisecond
	t.Cleanup(func() { readyLimit, readyStep = oldLimit, oldStep })
}

// shortSocket returns a socket path short enough for the unix path limit.
func shortSocket(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "wr")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, "s")
}

func TestWaitListening(t *testing.T) {
	t.Run("returns once something listens", func(t *testing.T) {
		shrinkReady(t, 5*time.Second)
		sock := shortSocket(t)
		ln, err := net.Listen("unix", sock)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = ln.Close() })
		if err := waitListening(context.Background(), sock, make(chan error), time.Now().Add(readyLimit)); err != nil {
			t.Fatalf("waitListening = %v, want nil", err)
		}
	})

	t.Run("server exit wins", func(t *testing.T) {
		shrinkReady(t, 5*time.Second)
		exited := make(chan error, 1)
		exited <- errors.New("boom")
		err := waitListening(context.Background(), shortSocket(t), exited, time.Now().Add(readyLimit))
		if err == nil || !strings.Contains(err.Error(), "boom") {
			t.Fatalf("waitListening = %v, want the exit error", err)
		}
	})

	t.Run("cancelled context", func(t *testing.T) {
		shrinkReady(t, 5*time.Second)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := waitListening(ctx, shortSocket(t), make(chan error), time.Now().Add(readyLimit)); !errors.Is(err, context.Canceled) {
			t.Fatalf("waitListening = %v, want context.Canceled", err)
		}
	})

	t.Run("fails after the limit", func(t *testing.T) {
		shrinkReady(t, 50*time.Millisecond)
		err := waitListening(context.Background(), shortSocket(t), make(chan error), time.Now().Add(readyLimit))
		if err == nil || !strings.Contains(err.Error(), "did not answer") {
			t.Fatalf("waitListening = %v, want a limit error", err)
		}
	})
}

func TestWaitListening_SharedDeadline(t *testing.T) {
	shrinkReady(t, 5*time.Second)
	start := time.Now()
	err := waitListening(context.Background(), shortSocket(t), make(chan error), time.Now().Add(-time.Second))
	if err == nil || !strings.Contains(err.Error(), "did not answer") {
		t.Fatalf("waitListening = %v, want a limit error", err)
	}
	if took := time.Since(start); took > time.Second {
		t.Fatalf("waitListening took %s, want it to use the caller's passed deadline", took)
	}
}

func TestSleepOrDone(t *testing.T) {
	t.Run("nil after the step", func(t *testing.T) {
		if err := sleepOrDone(context.Background(), make(chan error), time.Millisecond); err != nil {
			t.Fatalf("sleepOrDone = %v, want nil", err)
		}
	})

	t.Run("exit error", func(t *testing.T) {
		exited := make(chan error, 1)
		exited <- errors.New("boom")
		err := sleepOrDone(context.Background(), exited, time.Minute)
		if err == nil || !strings.Contains(err.Error(), "boom") {
			t.Fatalf("sleepOrDone = %v, want the exit error", err)
		}
	})

	t.Run("cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := sleepOrDone(ctx, make(chan error), time.Minute); !errors.Is(err, context.Canceled) {
			t.Fatalf("sleepOrDone = %v, want context.Canceled", err)
		}
	})
}
