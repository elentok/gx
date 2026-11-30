package nativerunner_test

import (
	"log/slog"
	"sync"
	"testing"

	"github.com/elentok/gx/nativerunner"
)

// The server hands a shared runner its logger again on every session list
// request. Only the race detector can fail this test.
func TestSetLog_ConcurrentWithUse(t *testing.T) {
	t.Parallel()
	for name, runner := range map[string]interface{ SetLog(*slog.Logger) }{
		"pty":      &nativerunner.Pty{},
		"headless": &nativerunner.Headless{},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var wg sync.WaitGroup
			for range 2 {
				wg.Go(func() { runner.SetLog(slog.New(slog.DiscardHandler)) })
			}
			wg.Wait()
		})
	}
}
