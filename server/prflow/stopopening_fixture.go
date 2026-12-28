//go:build gxfixture

package prflow

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// heldInFixture holds a page's Stop opening PR for the GX_HOLD_STOP_OPENING
// duration, so the fixture can show Stopping…. Unset means no hold.
func heldInFixture(stop http.HandlerFunc) http.HandlerFunc {
	v := os.Getenv("GX_HOLD_STOP_OPENING")
	if v == "" {
		return stop
	}
	hold, err := time.ParseDuration(v)
	if err != nil {
		panic(fmt.Sprintf("GX_HOLD_STOP_OPENING: %v", err))
	}
	// Server shutdown waits for requests in flight, so a signal ends the hold.
	stopping, _ := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	return holdResponse(hold, stopping.Done(), stop)
}

// holdResponse sends the headers before it waits: the page's fetch stays pending
// on the body, and the mock check, which waits for open requests but not for
// event streams, still sees a settled page.
func holdResponse(hold time.Duration, release <-chan struct{}, stop http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		rc := http.NewResponseController(w)
		// Without full duplex an HTTP/1 server closes the unread request body on
		// flush, and stop then cannot read it.
		_ = rc.EnableFullDuplex()
		_ = rc.Flush()
		select {
		case <-release:
		case <-time.After(hold):
		}
		stop(w, r)
	}
}
