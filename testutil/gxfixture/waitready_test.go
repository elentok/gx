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
		if err := waitListening(context.Background(), sock, make(chan error)); err != nil {
			t.Fatalf("waitListening = %v, want nil", err)
		}
	})

	t.Run("server exit wins", func(t *testing.T) {
		shrinkReady(t, 5*time.Second)
		exited := make(chan error, 1)
		exited <- errors.New("boom")
		err := waitListening(context.Background(), shortSocket(t), exited)
		if err == nil || !strings.Contains(err.Error(), "boom") {
			t.Fatalf("waitListening = %v, want the exit error", err)
		}
	})

	t.Run("cancelled context", func(t *testing.T) {
		shrinkReady(t, 5*time.Second)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := waitListening(ctx, shortSocket(t), make(chan error)); !errors.Is(err, context.Canceled) {
			t.Fatalf("waitListening = %v, want context.Canceled", err)
		}
	})

	t.Run("fails after the limit", func(t *testing.T) {
		shrinkReady(t, 50*time.Millisecond)
		err := waitListening(context.Background(), shortSocket(t), make(chan error))
		if err == nil || !strings.Contains(err.Error(), "did not answer") {
			t.Fatalf("waitListening = %v, want a limit error", err)
		}
	})
}
