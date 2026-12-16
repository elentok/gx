package server

import (
	"github.com/elentok/gx/server/slicereorder"
	"github.com/elentok/gx/server/wire"
)

// sliceReorderRoutes lists POST /v1/epics/slices-order. The Reorderer is built
// per request, as s.epics and s.queue are set after the routes are assembled.
func sliceReorderRoutes(s *Server) []wire.Route {
	return slicereorder.Routes(func() *slicereorder.Reorderer {
		return &slicereorder.Reorderer{
			Projects: s.projects, Queue: s.queue,
			LockBlockers: func() func() { s.epics.BlockerMu.Lock(); return s.epics.BlockerMu.Unlock },
			Refresh:      s.idx.Refresh, Rescan: s.idx.Rescan, Kick: s.guards.Kick,
			ReorderHeld: s.cfg.ReorderHeld,
		}
	})
}
