// Package lifetime says when a fixture ends and why.
package lifetime

import (
	"context"
	"errors"
	"os"
	"os/signal"
	"syscall"
	"time"
)

const (
	// TTL caps a fixture a caller forgot to stop.
	TTL        = 2 * time.Hour
	ParentPoll = time.Second
)

// Watch blocks until the fixture should stop: "parent" when the
// process that started it is gone (its pid changes, as the kernel reparents an
// orphan), "ttl" after ttl, or "" when ctx ends first. A fixture started with
// nohup or & outlives the shell that started it, so the parent check is what
// stops a leaked one.
func Watch(ctx context.Context, parent int, getppid func() int, ttl, poll time.Duration) string {
	timer := time.NewTimer(ttl)
	defer timer.Stop()
	tick := time.NewTicker(poll)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return ""
		case <-timer.C:
			return "ttl"
		case <-tick.C:
			if getppid() != parent {
				return "parent"
			}
		}
	}
}

type signalStop struct{ sig os.Signal }

func (s signalStop) Error() string {
	if s.sig == syscall.SIGTERM {
		return "received SIGTERM"
	}
	return "received " + s.sig.String()
}

// ErrStopRequest is the cancel cause of `gxfixture stop`.
var ErrStopRequest = errors.New("stop request (gxfixture stop)")

// SignalContext is signal.NotifyContext with the signal kept as the cancel
// cause. One goroutine receives, records and cancels, so a reader of the done
// context never sees it before the cause.
func SignalContext() (context.Context, context.CancelCauseFunc) {
	ctx, cancel := context.WithCancelCause(context.Background())
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		select {
		case s := <-signals:
			cancel(signalStop{s})
		case <-ctx.Done():
		}
	}()
	return ctx, func(cause error) {
		signal.Stop(signals)
		cancel(cause)
	}
}

// EndReason says why a fixture ended: life is what Watch returned, and
// cause is why the context was cancelled when life is empty.
func EndReason(life string, cause error, ttl time.Duration) string {
	switch life {
	case "parent":
		return "the parent process is gone"
	case "ttl":
		return "the lifetime limit of " + ttl.String() + " was reached"
	}
	return cause.Error()
}
