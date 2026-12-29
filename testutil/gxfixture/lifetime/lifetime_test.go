package lifetime

import (
	"context"
	"os"
	"syscall"
	"testing"
	"time"
)

func TestWatch_EndsWhenTheParentDiesOrTheTTLPasses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		ppid   int
		ttl    time.Duration
		reason string
	}{
		{"parent died", 1, time.Hour, "parent"},
		{"ttl passed", 42, time.Millisecond, "ttl"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			got := Watch(ctx, 42, func() int { return tc.ppid }, tc.ttl, time.Millisecond)
			if got != tc.reason {
				t.Errorf("Watch() = %q, want %q", got, tc.reason)
			}
		})
	}
}

func TestEndReason_NamesWhyTheFixtureEnded(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		life  string
		cause error
		want  string
	}{
		{"SIGTERM", "", signalStop{syscall.SIGTERM}, "received SIGTERM"},
		{"interrupt", "", signalStop{os.Interrupt}, "received interrupt"},
		{"stop request", "", ErrStopRequest, "stop request (gxfixture stop)"},
		{"parent died", "parent", nil, "the parent process is gone"},
		{"ttl passed", "ttl", nil, "the lifetime limit of 2h0m0s was reached"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := EndReason(tc.life, tc.cause, 2*time.Hour); got != tc.want {
				t.Errorf("EndReason() = %q, want %q", got, tc.want)
			}
		})
	}
}
