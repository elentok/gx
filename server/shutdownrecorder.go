package server

import "sync/atomic"

// shutdownRecorder is nil in production; a test sets it to observe the order
// Serve stops its parts in.
var shutdownRecorder atomic.Pointer[func(step string)]

// SetShutdownRecorder makes Serve report each shutdown step to rec; nil clears
// it. It is exported only so lifecycle's tests can reach it.
func SetShutdownRecorder(rec func(step string)) {
	if rec == nil {
		shutdownRecorder.Store(nil)
		return
	}
	shutdownRecorder.Store(&rec)
}

func notifyShutdownRecorder(step string) {
	if rec := shutdownRecorder.Load(); rec != nil {
		(*rec)(step)
	}
}
